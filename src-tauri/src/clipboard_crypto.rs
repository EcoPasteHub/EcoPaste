//! Versioned, authenticated clipboard messages and local password storage.

use crate::clipboard::{
    build_item_with_settings, persist_and_notify, write_to_clipboard, ClipboardPayload, ImageStore,
    TextPayload, WritebackGuard,
};
use crate::core::{AppError, Result};
use crate::db::{
    items::find_item_by_id,
    models::{ClipboardKind, ClipboardSubKind},
    DatabaseState,
};
use crate::settings::{Capture, Sensitive, SettingsStore};
use argon2::{Algorithm, Argon2, Params, Version};
use base64::{engine::general_purpose::STANDARD, Engine};
use chacha20poly1305::{aead::Aead, KeyInit, XChaCha20Poly1305, XNonce};
use rand::{rngs::OsRng, RngCore};
use std::sync::Arc;
use tauri::{AppHandle, Manager};
use zeroize::Zeroizing;

const PREFIX: &str = "-----BEGIN ECOPASTE ENCRYPTED V1-----\n";
const SUFFIX: &str = "\n-----END ECOPASTE ENCRYPTED V1-----";
const SERVICE: &str = if cfg!(dev) {
    "com.ayangweb.eco-paste.clipboard-encryption.dev"
} else {
    "com.ayangweb.eco-paste.clipboard-encryption"
};
const ACCOUNT: &str = "default-password";
const SALT_LEN: usize = 16;
const NONCE_LEN: usize = 24;
const TAG_LEN: usize = 16;

fn derive_key(password: &str, salt: &[u8]) -> anyhow::Result<Zeroizing<[u8; 32]>> {
    let mut key = Zeroizing::new([0; 32]);
    let params = Params::new(19_456, 2, 1, Some(32))
        .map_err(|err| anyhow::anyhow!("invalid key derivation parameters: {err}"))?;
    Argon2::new(Algorithm::Argon2id, Version::V0x13, params)
        .hash_password_into(password.as_bytes(), salt, key.as_mut())
        .map_err(|err| anyhow::anyhow!("key derivation: {err}"))?;
    Ok(key)
}

/// Encrypts UTF-8 text in a versioned, authenticated envelope.
pub fn encrypt(text: &str, password: &str) -> anyhow::Result<String> {
    let mut salt = [0; SALT_LEN];
    let mut nonce = [0; NONCE_LEN];
    OsRng.fill_bytes(&mut salt);
    OsRng.fill_bytes(&mut nonce);
    let key = derive_key(password, &salt)?;
    let cipher = XChaCha20Poly1305::new_from_slice(key.as_ref())?;
    let encrypted = cipher
        .encrypt(XNonce::from_slice(&nonce), text.as_bytes())
        .map_err(|_| anyhow::anyhow!("encryption failed"))?;
    let mut bytes = Vec::with_capacity(SALT_LEN + NONCE_LEN + encrypted.len());
    bytes.extend_from_slice(&salt);
    bytes.extend_from_slice(&nonce);
    bytes.extend_from_slice(&encrypted);
    Ok(format!("{PREFIX}{}{SUFFIX}", STANDARD.encode(bytes)))
}

/// Recognizes the complete envelope without exposing its contents.
pub fn is_encrypted(text: &str) -> bool {
    text.starts_with(PREFIX) && text.ends_with(SUFFIX)
}

pub fn has_encrypted_prefix(text: &str) -> bool {
    text.starts_with(PREFIX.trim_end())
}

/// Authenticates and decrypts an envelope before returning its plaintext.
pub fn decrypt(text: &str, password: &str) -> anyhow::Result<String> {
    let normalized = text.replace("\r\n", "\n");
    if !is_encrypted(&normalized) {
        anyhow::bail!("invalid encrypted message");
    }
    let body = normalized
        .strip_prefix(PREFIX)
        .and_then(|s| s.strip_suffix(SUFFIX))
        .ok_or_else(|| anyhow::anyhow!("invalid encrypted message"))?;
    let bytes = STANDARD.decode(body)?;
    if bytes.len() < SALT_LEN + NONCE_LEN + TAG_LEN {
        anyhow::bail!("invalid encrypted message");
    }
    let key = derive_key(password, &bytes[..SALT_LEN])?;
    let cipher = XChaCha20Poly1305::new_from_slice(key.as_ref())?;
    let plaintext = cipher
        .decrypt(
            XNonce::from_slice(&bytes[SALT_LEN..SALT_LEN + NONCE_LEN]),
            &bytes[SALT_LEN + NONCE_LEN..],
        )
        .map_err(|_| anyhow::anyhow!("authentication failed"))?;
    Ok(String::from_utf8(plaintext)?)
}

fn credential() -> anyhow::Result<keyring::Entry> {
    Ok(keyring::Entry::new(SERVICE, ACCOUNT)?)
}

pub fn default_password() -> anyhow::Result<Option<Zeroizing<String>>> {
    match credential()?.get_password() {
        Ok(value) => Ok(Some(Zeroizing::new(value))),
        Err(keyring::Error::NoEntry) => Ok(None),
        Err(err) => Err(err.into()),
    }
}

pub fn set_default_password(password: &str) -> anyhow::Result<()> {
    credential()?.set_password(password)?;
    Ok(())
}

pub fn clear_default_password() -> anyhow::Result<()> {
    match credential()?.delete_credential() {
        Ok(()) | Err(keyring::Error::NoEntry) => Ok(()),
        Err(err) => Err(err.into()),
    }
}

pub fn credential_error(app: &AppHandle, err: anyhow::Error) -> AppError {
    log::warn!("clipboard credential store: {err}");
    let lang = app.state::<SettingsStore>().snapshot().appearance.language;
    let message = crate::i18n::commands::label(
        lang,
        crate::i18n::commands::Key::CryptoCredentialUnavailable,
    );
    AppError::Other(anyhow::anyhow!(message))
}

/// Encrypts or decrypts a selected item and writes the result to the clipboard.
pub async fn transform_item(
    app: &AppHandle,
    id: &str,
    password: String,
    decrypting: bool,
) -> Result<bool> {
    use crate::i18n::commands::{label, Key};
    let lang = app.state::<SettingsStore>().snapshot().appearance.language;
    let password = Zeroizing::new(password);
    let password = if password.is_empty() {
        let credential = tauri::async_runtime::spawn_blocking(default_password);
        credential
            .await
            .map_err(|_| {
                AppError::Other(anyhow::anyhow!(label(lang, Key::CryptoPasswordUnavailable)))
            })?
            .map_err(|_| {
                AppError::Other(anyhow::anyhow!(label(lang, Key::CryptoPasswordUnavailable)))
            })?
            .filter(|value| !value.is_empty())
            .ok_or_else(|| {
                AppError::Other(anyhow::anyhow!(label(lang, Key::CryptoPasswordRequired)))
            })?
    } else {
        password
    };
    let pool = app.state::<DatabaseState>().pool().await;
    let item = find_item_by_id(&pool, id)
        .await?
        .ok_or_else(|| AppError::Other(anyhow::anyhow!("clipboard item not found")))?;
    if item.kind != ClipboardKind::Text {
        return Err(AppError::Other(anyhow::anyhow!(label(
            lang,
            Key::CryptoTextRequired
        ))));
    }
    let text = if matches!(
        item.sub_kind,
        Some(ClipboardSubKind::Html | ClipboardSubKind::Rtf)
    ) {
        item.search_text
            .as_deref()
            .filter(|value| !value.is_empty())
            .ok_or_else(|| {
                AppError::Other(anyhow::anyhow!(label(lang, Key::CryptoPlainUnavailable)))
            })?
    } else {
        &item.content
    };
    let text = text.to_owned();
    let result = tauri::async_runtime::spawn_blocking(move || {
        if decrypting {
            decrypt(&text, &password)
        } else {
            encrypt(&text, &password)
        }
    })
    .await
    .map_err(|err| AppError::Other(anyhow::anyhow!(err)))?
    .map_err(|err| {
        if decrypting {
            AppError::Other(anyhow::anyhow!(label(lang, Key::CryptoInvalid)))
        } else {
            AppError::Other(err)
        }
    })?;
    let payload = ClipboardPayload::Text(TextPayload {
        text: result,
        html: None,
        rtf: None,
    });
    let store = app.state::<ImageStore>();
    let capture = Capture {
        text: true,
        max_text_mb: 0,
        ..Capture::default()
    };
    let mut write_item =
        build_item_with_settings(&store, &payload, &capture, &Sensitive::default(), true)?
            .ok_or_else(|| AppError::Other(anyhow::anyhow!("empty result")))?;
    let stored = if decrypting {
        let settings = app.state::<SettingsStore>().snapshot();
        build_item_with_settings(
            &store,
            &payload,
            &settings.clipboard.capture,
            &settings.clipboard.sensitive,
            true,
        )?
    } else {
        Some(write_item.clone())
    };
    let guard = app.state::<Arc<WritebackGuard>>();
    guard.suppress(write_item.content_hash.clone());
    if let ClipboardPayload::Text(text) = &payload {
        write_item.search_text = Some(text.text.clone());
    }
    write_to_clipboard(&store, &guard, &write_item, true)?;
    if let Some(item) = stored {
        if let Err(err) = persist_and_notify(app, &pool, &item, None).await {
            log::warn!("failed to save transformed clipboard item: {err}");
            return Ok(false);
        }
    }
    Ok(true)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn authenticated_round_trip_and_tampering() {
        let encoded = encrypt("你好\nworld", "a").unwrap();
        assert!(is_encrypted(&encoded));
        assert_eq!(decrypt(&encoded, "a").unwrap(), "你好\nworld");
        assert_eq!(
            decrypt(&encoded.replace('\n', "\r\n"), "a").unwrap(),
            "你好\nworld"
        );
        assert!(decrypt(&encoded, "wrong").is_err());
        assert!(decrypt(&encoded[..encoded.len() - 1], "a").is_err());
        let mut bytes = STANDARD
            .decode(
                encoded
                    .strip_prefix(PREFIX)
                    .unwrap()
                    .strip_suffix(SUFFIX)
                    .unwrap(),
            )
            .unwrap();
        *bytes.last_mut().unwrap() ^= 1;
        assert!(decrypt(&format!("{PREFIX}{}{SUFFIX}", STANDARD.encode(bytes)), "a").is_err());
    }

    #[test]
    fn protocol_v1_vector() {
        let salt = [0x11; SALT_LEN];
        let nonce = [0x22; NONCE_LEN];
        let key = derive_key("example password", &salt).unwrap();
        let cipher = XChaCha20Poly1305::new_from_slice(key.as_ref()).unwrap();
        let encrypted = cipher
            .encrypt(XNonce::from_slice(&nonce), "Hello\n世界".as_bytes())
            .unwrap();
        let mut bytes = salt.to_vec();
        bytes.extend_from_slice(&nonce);
        bytes.extend_from_slice(&encrypted);
        let expected = "ERERERERERERERERERERESIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiItS6ANMTHk8ttumAcjx36Kp/DIFKL4IPrA7+JRE=";
        assert_eq!(STANDARD.encode(bytes), expected);
        let envelope = format!("{PREFIX}{expected}{SUFFIX}");
        assert_eq!(
            decrypt(&envelope, "example password").unwrap(),
            "Hello\n世界"
        );
    }
}
