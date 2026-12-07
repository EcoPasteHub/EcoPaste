use crate::i18n::keys::CommandKey as Key;

/// 返回简体中文 Tauri 命令错误根因文案。
pub fn label(key: Key) -> &'static str {
    match key {
        Key::CryptoPasswordUnavailable => "无法读取默认密码，请输入本次密码",
        Key::CryptoCredentialUnavailable => "无法访问系统凭据存储",
        Key::CryptoPasswordRequired => "请输入密码或设置默认密码",
        Key::CryptoTextRequired => "请选择文本记录",
        Key::CryptoPlainUnavailable => "无法获取纯文本，请重新复制文字",
        Key::CryptoInvalid => "密码错误或密文已损坏",
        Key::DragSourceFilesMissing => "拖拽源文件已不存在",
        Key::DragImageMissing => "图片文件已不存在",
        Key::DragTextEmpty => "文本内容为空",
        Key::ExternalUrlUnsupported => "只能打开 http 或 https 开头的链接",
    }
}
