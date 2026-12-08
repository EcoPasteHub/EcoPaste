import type { ClipboardItem } from "@/types/clipboard";
import type { Display, ImagePreviewSize } from "@/types/settings";

/**
 * 列表图片预览高度常量，必须与 Rust `src-tauri/src/settings/model.rs` 中的
 * `IMAGE_PREVIEW_HEIGHT_*` 常量保持严格同步。
 */
export const IMAGE_PREVIEW_SIZE_HEIGHTS: Record<
  Exclude<ImagePreviewSize, "custom">,
  number
> = {
  large: 280,
  medium: 180,
  small: 120,
};

export const IMAGE_PREVIEW_CUSTOM_HEIGHT_MIN = 80;
export const IMAGE_PREVIEW_CUSTOM_HEIGHT_MAX = 480;
export const IMAGE_PREVIEW_CUSTOM_HEIGHT_STEP = 10;

/**
 * 置顶吸顶项（Virtuoso `TopItemList`）的图片最大高度上限，
 * 避免 1-2 张大尺寸置顶图占满 600px 默认剪贴板窗口、遮挡下方普通列表。
 */
export const PINNED_IMAGE_PREVIEW_MAX_HEIGHT = 96;

export const IMAGE_PREVIEW_SIZE_OPTIONS: Array<{ value: ImagePreviewSize }> = [
  { value: "small" },
  { value: "medium" },
  { value: "large" },
  { value: "custom" },
];

/**
 * 解析当前生效的列表图片内联预览最大高度（px），与 Rust `Display::image_preview_height` 保持一致。
 */
export function resolveImagePreviewHeight(
  display: Pick<Display, "imageMaxHeight" | "imagePreviewSize">,
) {
  const { imageMaxHeight, imagePreviewSize } = display;

  if (imagePreviewSize === "custom") {
    return Math.min(
      IMAGE_PREVIEW_CUSTOM_HEIGHT_MAX,
      Math.max(
        IMAGE_PREVIEW_CUSTOM_HEIGHT_MIN,
        Math.round(imageMaxHeight || IMAGE_PREVIEW_SIZE_HEIGHTS.medium),
      ),
    );
  }

  return (
    IMAGE_PREVIEW_SIZE_HEIGHTS[imagePreviewSize] ??
    IMAGE_PREVIEW_SIZE_HEIGHTS.medium
  );
}

/**
 * 解析单张卡片实际使用的图片预览最大高度：置顶卡片在吸顶区收敛到紧凑高度。
 */
export function resolveCardImagePreviewHeight(
  display: Pick<Display, "imageMaxHeight" | "imagePreviewSize">,
  isPinned: boolean,
) {
  const baseHeight = resolveImagePreviewHeight(display);

  if (isPinned) {
    return Math.min(baseHeight, PINNED_IMAGE_PREVIEW_MAX_HEIGHT);
  }

  return baseHeight;
}

/**
 * 判断列表项是否以图片卡片形态展示（原生图片或单张可访问图片文件）。
 */
export function isImagePreviewItem(item: ClipboardItem | null | undefined) {
  if (!item) return false;

  if (item.kind === "image") return true;

  return item.kind === "files" && item.filesPreviewKind === "imagePreview";
}
