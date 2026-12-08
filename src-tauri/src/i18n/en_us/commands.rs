use crate::i18n::keys::CommandKey as Key;

/// 返回美式英文 Tauri 命令错误根因文案。
pub fn label(key: Key) -> &'static str {
    match key {
        Key::CryptoPasswordUnavailable => {
            "Cannot read the default password; enter a password for this operation"
        }
        Key::CryptoCredentialUnavailable => "Cannot access the system credential store",
        Key::CryptoPasswordRequired => "Enter a password or set a default password",
        Key::CryptoTextRequired => "Select a text item",
        Key::CryptoPlainUnavailable => "Plain text is unavailable; copy the text again",
        Key::CryptoInvalid => "Incorrect password or damaged encrypted text",
        Key::DragSourceFilesMissing => "The dragged source files no longer exist",
        Key::DragImageMissing => "The image file no longer exists",
        Key::DragTextEmpty => "Text content is empty",
        Key::ExternalUrlUnsupported => "Only links starting with http or https can be opened",
    }
}
