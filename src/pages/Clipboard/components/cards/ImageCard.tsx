import type { CSSProperties, FC, MouseEvent, SyntheticEvent } from "react";
import { useTranslation } from "react-i18next";
import { useSnapshot } from "valtio";
import AssetImage from "@/components/AssetImage";
import Tooltip from "@/components/Tooltip";
import { resolveCardImagePreviewHeight } from "@/constants/imagePreview";
import { settingsState } from "@/stores/settings";
import type { ClipboardItem } from "@/types/clipboard";
import { cn } from "@/utils/cn";

/** 低于该尺寸的小图标保持原始清晰度，避免拉伸到整卡宽度造成模糊。 */
const SMALL_IMAGE_THRESHOLD_PX = 128;
/** 宽高比超过该值的超宽细长横幅（如 3000x50）采用最小高度居中完整展示，避免缩成几像素细线。 */
const ULTRA_WIDE_ASPECT_RATIO = 6;
const SMALL_IMAGE_PADDING_Y = 16;
const ULTRA_WIDE_PADDING_Y = 8;

export interface ImageCardProps extends ClipboardItem {
  /**
   * 点击图片右上角预览图标时触发全尺寸 Quick-Look 预览。
   */
  onQuickLook?: () => void;
  /**
   * 卡片悬停或被键盘选中时展示预览按钮。
   */
  showQuickLookButton?: boolean;
}

/**
 * 图片类卡片：铺满可用卡片宽度展示内联预览，纵向长截图默认按顶部宽度适配裁切
 * （`object-cover object-top`）以保证顶部文字清晰可读；置顶项自动收敛高度避免占满视口；
 * 已知宽高时先用 `aspectRatio` 预留精确高度，避免 `react-virtuoso` 在图片解码前后跳动。
 */
const ImageCard: FC<ImageCardProps> = (props) => {
  const {
    height,
    imageThumbnailPath,
    isPinned,
    onQuickLook,
    showQuickLookButton = false,
    width,
  } = props;
  const { t } = useTranslation("clipboard");
  const { clipboard } = useSnapshot(settingsState);
  const maxHeight = resolveCardImagePreviewHeight(clipboard.display, isPinned);
  const hasDimensions =
    typeof width === "number" &&
    width > 0 &&
    typeof height === "number" &&
    height > 0;
  const isSmallImage =
    hasDimensions &&
    width < SMALL_IMAGE_THRESHOLD_PX &&
    height < SMALL_IMAGE_THRESHOLD_PX;
  const isUltraWideBanner =
    hasDimensions && !isSmallImage && width / height > ULTRA_WIDE_ASPECT_RATIO;

  const stopQuickLookEvent = (event: SyntheticEvent<HTMLButtonElement>) => {
    event.preventDefault();
    event.stopPropagation();
  };

  const handleQuickLookClick = (event: MouseEvent<HTMLButtonElement>) => {
    stopQuickLookEvent(event);
    onQuickLook?.();
  };

  const quickLookButton = onQuickLook ? (
    <Tooltip title={t("quickLook.openHint")}>
      <button
        aria-label={t("quickLook.open")}
        className={cn(
          "absolute top-1.5 right-1.5 flex size-6 items-center justify-center rounded-1.5 border border-ant-border bg-ant-container/90 text-ant-text shadow-xs backdrop-blur-sm transition-opacity duration-150 hover:border-ant-primary hover:text-ant-primary motion-reduce:transition-none",
          {
            "pointer-events-auto opacity-100": showQuickLookButton,
            "pointer-events-none opacity-0": !showQuickLookButton,
          },
        )}
        onAuxClick={stopQuickLookEvent}
        onClick={handleQuickLookClick}
        onContextMenu={stopQuickLookEvent}
        onDoubleClick={stopQuickLookEvent}
        onMouseDown={stopQuickLookEvent}
        onPointerDown={stopQuickLookEvent}
        tabIndex={showQuickLookButton ? 0 : -1}
        type="button"
      >
        <i aria-hidden="true" className="i-lucide:expand text-xs" />
      </button>
    </Tooltip>
  ) : null;

  if (isSmallImage) {
    const smallFrameStyle: CSSProperties = { maxHeight };
    const smallImageStyle: CSSProperties = {
      maxHeight: Math.max(24, maxHeight - SMALL_IMAGE_PADDING_Y),
    };

    return (
      <div
        className="relative flex w-full shrink-0 items-center justify-center overflow-hidden rounded-1.5 border border-ant-border-secondary bg-ant-fill-quaternary p-2"
        style={smallFrameStyle}
      >
        <AssetImage
          alt={t("types.image")}
          className="block h-auto w-auto max-w-full object-contain"
          height={height}
          src={imageThumbnailPath}
          style={smallImageStyle}
          width={width}
        />

        {quickLookButton}
      </div>
    );
  }

  if (isUltraWideBanner) {
    const bannerFrameStyle: CSSProperties = { maxHeight };
    const bannerImageStyle: CSSProperties = {
      maxHeight: Math.max(32, maxHeight - ULTRA_WIDE_PADDING_Y),
    };

    return (
      <div
        className="relative flex min-h-12 w-full shrink-0 items-center justify-center overflow-hidden rounded-1.5 border border-ant-border-secondary bg-ant-fill-quaternary p-1"
        style={bannerFrameStyle}
      >
        <AssetImage
          alt={t("types.image")}
          className="block h-auto w-full object-contain"
          height={height}
          src={imageThumbnailPath}
          style={bannerImageStyle}
          width={width}
        />

        {quickLookButton}
      </div>
    );
  }

  const frameStyle: CSSProperties = hasDimensions
    ? {
        aspectRatio: `${width} / ${height}`,
        maxHeight,
      }
    : {
        maxHeight,
      };
  const fallbackImageStyle: CSSProperties | undefined = hasDimensions
    ? void 0
    : { maxHeight };

  return (
    <div
      className="relative w-full shrink-0 overflow-hidden rounded-1.5 border border-ant-border-secondary bg-ant-fill-quaternary"
      style={frameStyle}
    >
      <AssetImage
        alt={t("types.image")}
        className={cn("block object-cover object-top", {
          "h-auto w-full": !hasDimensions,
          "size-full": hasDimensions,
        })}
        height={hasDimensions ? height : void 0}
        src={imageThumbnailPath}
        style={fallbackImageStyle}
        width={hasDimensions ? width : void 0}
      />

      {quickLookButton}
    </div>
  );
};

export default ImageCard;
