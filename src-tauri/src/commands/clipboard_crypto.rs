use crate::core::{AppError, Result};
use tauri::{AppHandle, Manager};

#[tauri::command]
pub async fn transform_clipboard_text(
    app: AppHandle,
    id: String,
    password: String,
    decrypting: bool,
) -> Result<bool> {
    crate::clipboard_crypto::transform_item(&app, &id, password, decrypting).await
}

#[tauri::command]
pub async fn set_clipboard_crypto_password(app: AppHandle, password: String) -> Result<()> {
    let password = zeroize::Zeroizing::new(password);
    if password.is_empty() {
        let lang = app
            .state::<crate::settings::SettingsStore>()
            .snapshot()
            .appearance
            .language;
        return Err(AppError::Other(anyhow::anyhow!(
            crate::i18n::commands::label(lang, crate::i18n::commands::Key::CryptoPasswordRequired)
        )));
    }
    crate::clipboard_crypto::set_default_password(&password)
        .map_err(|err| crate::clipboard_crypto::credential_error(&app, err))
}

#[tauri::command]
pub async fn clear_clipboard_crypto_password(app: AppHandle) -> Result<()> {
    crate::clipboard_crypto::clear_default_password()
        .map_err(|err| crate::clipboard_crypto::credential_error(&app, err))
}
