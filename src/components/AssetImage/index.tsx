import { convertFileSrc } from "@tauri-apps/api/core";
import type { FC, ImgHTMLAttributes, SyntheticEvent } from "react";
import { useState } from "react";
import { cn } from "@/utils/cn";

/** 加载失败后的最大重试次数。 */
const MAX_RETRY = 2;

interface AssetImageProps
  extends Omit<ImgHTMLAttributes<HTMLImageElement>, "src"> {
  src?: string | null;
  protocol?: string;
}

interface FailedState {
  src: string;
  attempts: number;
}

/**
 * 统一渲染 Tauri 本地文件图片：输入文件路径，内部转成 webview 可加载 URL。
 *
 * 加载失败时追加查询参数重试：webview 会按 URL 缓存失败结果，长驻窗口里同一路径
 * 一旦加载失败（文件尚未写完、短暂占用等）就会一直显示破图，换 URL 才能重新请求。
 * asset 协议只按路径取文件，查询参数不影响读取。
 */
const AssetImage: FC<AssetImageProps> = (props) => {
  const { alt, protocol, src, className, onError, ...rest } = props;
  const [failed, setFailed] = useState<FailedState | null>(null);

  if (!src) return null;

  const attempts = failed?.src === src ? failed.attempts : 0;

  const handleError = (event: SyntheticEvent<HTMLImageElement, Event>) => {
    onError?.(event);

    if (attempts >= MAX_RETRY) return;

    setFailed({ attempts: attempts + 1, src });
  };

  return (
    <img
      alt={alt}
      src={toAssetUrl(src, protocol, attempts)}
      {...rest}
      className={cn("pointer-events-none", className)}
      onError={handleError}
    />
  );
};

/**
 * 把本地文件路径转为 webview 可访问地址；空路径返回空字符串以避免异常。
 */
const toAssetUrl = (
  filePath?: string | null,
  protocol?: string,
  attempts = 0,
) => {
  if (!filePath) return "";

  const url = protocol
    ? convertFileSrc(filePath, protocol)
    : convertFileSrc(filePath);

  if (attempts === 0) return url;

  return `${url}?retry=${attempts}`;
};

export default AssetImage;
