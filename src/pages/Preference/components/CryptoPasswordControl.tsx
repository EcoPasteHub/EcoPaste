import { Button, Input, Modal } from "antd";
import type { ChangeEvent, FC } from "react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  clearClipboardCryptoPassword,
  setClipboardCryptoPassword,
} from "@/commands";
import { getMessageApi } from "@/utils/feedback";

/** Manages the default encryption password without putting it in settings state. */
const CryptoPasswordControl: FC = () => {
  const { t } = useTranslation("preferences");
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);

  const close = () => {
    if (busy) return;
    setOpen(false);
    setPassword("");
  };

  const change = (event: ChangeEvent<HTMLInputElement>) => {
    setPassword(event.target.value);
  };

  const save = async () => {
    if (!password || busy) return;
    setBusy(true);
    try {
      await setClipboardCryptoPassword(password);
      setPassword("");
      setOpen(false);
      getMessageApi().success(t("crypto.saved"));
    } catch {
      // The command wrapper reports errors.
    } finally {
      setBusy(false);
    }
  };

  const clear = async () => {
    if (busy) return;
    setBusy(true);
    try {
      await clearClipboardCryptoPassword();
      setPassword("");
      setOpen(false);
      getMessageApi().success(t("crypto.cleared"));
    } catch {
      // The command wrapper reports errors.
    } finally {
      setBusy(false);
    }
  };

  const show = () => {
    setOpen(true);
  };

  return (
    <div className="flex items-center justify-between gap-4 border-ant-split border-t px-4 py-3">
      <div>
        <div>{t("crypto.title")}</div>
        <div className="text-ant-secondary text-sm">
          {t("crypto.description")}
        </div>
      </div>
      <Button onClick={show}>{t("crypto.manage")}</Button>
      <Modal
        confirmLoading={busy}
        footer={(_, { OkBtn, CancelBtn }) => {
          return (
            <>
              <Button danger disabled={busy} onClick={clear}>
                {t("crypto.clear")}
              </Button>
              <CancelBtn />
              <OkBtn />
            </>
          );
        }}
        okButtonProps={{ disabled: !password }}
        onCancel={close}
        onOk={save}
        open={open}
        title={t("crypto.title")}
      >
        <Input.Password
          onChange={change}
          placeholder={t("crypto.placeholder")}
          value={password}
        />
      </Modal>
    </div>
  );
};

export default CryptoPasswordControl;
