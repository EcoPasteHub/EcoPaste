import { Empty, Spin } from "antd";
import { motion } from "motion/react";
import type {
  CSSProperties,
  FC,
  MouseEvent as ReactMouseEvent,
  SyntheticEvent,
} from "react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { ClipboardPreviewPayload, ClipboardPreviewRect } from "@/commands";
import AssetImage from "@/components/AssetImage";
import CustomIconButton from "@/components/CustomIconButton";
import Tooltip from "@/components/Tooltip";
import { cn } from "@/utils/cn";
import {
  PREVIEW_CONNECTOR_VARIANTS,
  PREVIEW_PANEL_TRANSITION,
  PREVIEW_PANEL_VARIANTS,
} from "../constants";
import { formatBytes } from "./PreviewContent";

const QUICK_LOOK_OUTER_MARGIN = 64;
const QUICK_LOOK_HEADER_HEIGHT = 48;
const QUICK_LOOK_FOOTER_HEIGHT = 36;
const QUICK_LOOK_BODY_PADDING = 32;

type QuickLookZoomMode = "fit" | "actual";

interface NaturalDimensions {
  height: number;
  width: number;
}

export interface ImageQuickLookProps {
  active: boolean;
  error: boolean;
  itemId: string;
  loading: boolean;
  overlayRect: ClipboardPreviewRect;
  payload: ClipboardPreviewPayload | null;
  onClose: () => void;
}

/**
 * 全尺寸图片 Quick-Look 预览层：覆盖当前屏幕工作区居中展示原图，
 * 支持适应屏幕与 1:1 原始像素（纵向滚动）切换，点击遮罩或关闭按钮即收起。
 */
const ImageQuickLook: FC<ImageQuickLookProps> = (props) => {
  const { active, error, itemId, loading, onClose, overlayRect, payload } =
    props;
  const { t } = useTranslation("preview");
  const [zoomMode, setZoomMode] = useState<QuickLookZoomMode>("fit");
  const [naturalSize, setNaturalSize] = useState<NaturalDimensions | null>(
    null,
  );
  const [imageLoadedKey, setImageLoadedKey] = useState<string | null>(null);
  const [imageFailedKey, setImageFailedKey] = useState<string | null>(null);
  const [retryNonce, setRetryNonce] = useState(0);
  const [prevActive, setPrevActive] = useState(active);
  const imagePath = payload?.imagePath ?? null;
  const imageInstanceKey = imagePath ? `${itemId}:${imagePath}` : null;

  // 同一条目失败后在退出动画窗口内重新打开 Quick Look 时，于渲染期清除失败态并强制重建 img，避免先闪一帧错误态。
  if (prevActive !== active) {
    setPrevActive(active);
    if (!prevActive && active && imageFailedKey !== null) {
      setImageFailedKey(null);
      setImageLoadedKey(null);
      setRetryNonce((nonce) => {
        return nonce + 1;
      });
    }
  }

  // biome-ignore lint/correctness/useExhaustiveDependencies: 切换条目时重置缩放、自然尺寸与图片加载/失败状态，允许切回后重新加载
  useEffect(() => {
    setZoomMode("fit");
    setNaturalSize(null);
    setImageLoadedKey(null);
    setImageFailedKey(null);
  }, [itemId]);

  const dialogMaxWidth = Math.max(
    360,
    Math.floor(overlayRect.width - QUICK_LOOK_OUTER_MARGIN),
  );
  const dialogMaxHeight = Math.max(
    280,
    Math.floor(overlayRect.height - QUICK_LOOK_OUTER_MARGIN),
  );
  const bodyMaxHeight = Math.max(
    180,
    dialogMaxHeight - QUICK_LOOK_HEADER_HEIGHT - QUICK_LOOK_FOOTER_HEIGHT,
  );
  const fitMaxImageWidth = Math.max(
    240,
    dialogMaxWidth - QUICK_LOOK_BODY_PADDING,
  );
  const fitMaxImageHeight = Math.max(
    140,
    bodyMaxHeight - QUICK_LOOK_BODY_PADDING,
  );

  const imageAvailable = Boolean(payload?.imageExists && imagePath);
  const imageLoadFailed =
    error || (imageInstanceKey !== null && imageFailedKey === imageInstanceKey);
  const imageReady =
    imageInstanceKey !== null && imageLoadedKey === imageInstanceKey;
  const showLoadingSpinner =
    loading || (imageAvailable && !imageLoadFailed && !imageReady);
  const resolvedWidth = payload?.imageWidth ?? naturalSize?.width ?? null;
  const resolvedHeight = payload?.imageHeight ?? naturalSize?.height ?? null;
  const resolvedSize = payload?.size ?? payload?.files[0]?.size ?? null;
  const title = loading
    ? t("title.loading")
    : imageLoadFailed
      ? t("title.loadFailed")
      : payload?.kind === "files" && payload.files[0]?.name
        ? payload.files[0].name
        : payload
          ? t("title.image")
          : t("title.loading");
  const meta =
    loading || imageLoadFailed || !payload
      ? ""
      : buildImageMeta(
          resolvedWidth,
          resolvedHeight,
          resolvedSize,
          t("meta.unknownSize"),
        );
  const isActualZoom = zoomMode === "actual";
  const dialogStyle: CSSProperties = {
    maxHeight: dialogMaxHeight,
    maxWidth: dialogMaxWidth,
  };
  const bodyStyle: CSSProperties = {
    maxHeight: bodyMaxHeight,
  };
  const fitImageStyle: CSSProperties = {
    maxHeight: fitMaxImageHeight,
    maxWidth: fitMaxImageWidth,
  };

  const handleBackdropClick = () => {
    onClose();
  };

  const handleDialogClick = (event: ReactMouseEvent<HTMLDivElement>) => {
    event.stopPropagation();
  };

  const handleToggleZoom = () => {
    setZoomMode((current) => {
      return current === "fit" ? "actual" : "fit";
    });
  };

  const handleImageLoad = (event: SyntheticEvent<HTMLImageElement>) => {
    if (imageInstanceKey) {
      setImageLoadedKey(imageInstanceKey);
    }

    const { naturalHeight, naturalWidth } = event.currentTarget;
    if (naturalWidth <= 0 || naturalHeight <= 0) return;

    setNaturalSize({ height: naturalHeight, width: naturalWidth });
  };

  const handleImageError = () => {
    if (!imageInstanceKey) return;

    setImageFailedKey(imageInstanceKey);
  };

  return (
    <motion.div
      animate={active ? "open" : "closed"}
      className="fixed inset-0 flex items-center justify-center bg-ant-mask/75 p-8 backdrop-blur-xs"
      initial="closed"
      onClick={handleBackdropClick}
      transition={PREVIEW_PANEL_TRANSITION}
      variants={PREVIEW_CONNECTOR_VARIANTS}
    >
      <motion.div
        animate={active ? "open" : "closed"}
        aria-label={title}
        aria-modal="true"
        className="relative flex min-w-80 flex-col overflow-hidden rounded-3 border border-ant-border bg-ant-container shadow-2xl"
        initial="closed"
        onClick={handleDialogClick}
        role="dialog"
        style={dialogStyle}
        transition={PREVIEW_PANEL_TRANSITION}
        variants={PREVIEW_PANEL_VARIANTS}
      >
        <div className="flex h-12 shrink-0 items-center justify-between gap-4 border-ant-border border-b px-4">
          <div className="min-w-0">
            <div className="truncate font-medium text-sm">{title}</div>
            {meta ? (
              <div className="truncate text-ant-secondary text-xs">{meta}</div>
            ) : null}
          </div>

          <div className="flex shrink-0 items-center gap-1">
            {imageAvailable && !imageLoadFailed && !loading ? (
              <Tooltip
                title={t(
                  isActualZoom
                    ? "quickLook.fitToScreen"
                    : "quickLook.actualSize",
                )}
              >
                <CustomIconButton
                  aria-label={t(
                    isActualZoom
                      ? "quickLook.fitToScreen"
                      : "quickLook.actualSize",
                  )}
                  icon={
                    <i
                      aria-hidden="true"
                      className={cn(
                        isActualZoom
                          ? "i-lucide:minimize-2"
                          : "i-lucide:maximize-2",
                      )}
                    />
                  }
                  onClick={handleToggleZoom}
                  size="small"
                  type={isActualZoom ? "primary" : "text"}
                />
              </Tooltip>
            ) : null}

            <Tooltip title={t("quickLook.closeHint")}>
              <CustomIconButton
                aria-label={t("quickLook.close")}
                icon={<i aria-hidden="true" className="i-lucide:x" />}
                onClick={onClose}
                size="small"
                type="text"
              />
            </Tooltip>
          </div>
        </div>

        <div
          className={cn("relative min-h-40 flex-1 bg-ant-fill-quaternary", {
            "flex items-center justify-center overflow-hidden p-4":
              !isActualZoom,
            "overflow-auto p-4": isActualZoom,
          })}
          style={bodyStyle}
        >
          {loading ? null : imageLoadFailed ? (
            <Empty
              description={t("empty.imageLoadFailed")}
              image={Empty.PRESENTED_IMAGE_SIMPLE}
            />
          ) : imageAvailable ? (
            isActualZoom ? (
              <div className="flex min-h-full w-max min-w-full items-start justify-center">
                <AssetImage
                  alt={t("image.alt")}
                  className={cn(
                    "pointer-events-auto block h-auto w-auto max-w-none shrink-0 cursor-zoom-out transition-opacity",
                    { "opacity-0": !imageReady },
                  )}
                  draggable={false}
                  key={`${imageInstanceKey}:${retryNonce}`}
                  onDoubleClick={handleToggleZoom}
                  onError={handleImageError}
                  onLoad={handleImageLoad}
                  src={imagePath}
                />
              </div>
            ) : (
              <AssetImage
                alt={t("image.alt")}
                className={cn(
                  "pointer-events-auto block cursor-zoom-in object-contain transition-opacity",
                  { "opacity-0": !imageReady },
                )}
                draggable={false}
                key={`${imageInstanceKey}:${retryNonce}`}
                onDoubleClick={handleToggleZoom}
                onError={handleImageError}
                onLoad={handleImageLoad}
                src={imagePath}
                style={fitImageStyle}
              />
            )
          ) : (
            <Empty
              description={t("empty.imageMissing")}
              image={Empty.PRESENTED_IMAGE_SIMPLE}
            />
          )}

          {showLoadingSpinner ? (
            <div className="pointer-events-none absolute inset-0 flex items-center justify-center bg-ant-mask/10">
              <Spin size="small" />
            </div>
          ) : null}
        </div>

        <div className="flex h-9 shrink-0 items-center justify-between gap-4 border-ant-border border-t px-4 text-ant-secondary text-xs">
          <span>{t("quickLook.hints.close")}</span>
          <span>{t("quickLook.hints.paste")}</span>
          <span>{t("quickLook.hints.navigate")}</span>
        </div>
      </motion.div>
    </motion.div>
  );
};

/**
 * 拼接图片尺寸与字节大小文案。
 */
function buildImageMeta(
  width: number | null,
  height: number | null,
  size: number | null,
  unknownSizeLabel: string,
) {
  const dimensions =
    width && height && width > 0 && height > 0
      ? `${width} × ${height}`
      : unknownSizeLabel;
  const sizeLabel = size === null ? "" : ` · ${formatBytes(size)}`;

  return `${dimensions}${sizeLabel}`;
}

export default ImageQuickLook;
