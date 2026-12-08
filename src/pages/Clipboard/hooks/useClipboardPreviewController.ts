import { useEventListener } from "ahooks";
import type { PointerEvent as ReactPointerEvent } from "react";
import { useEffect, useRef, useState } from "react";
import { useSnapshot } from "valtio";
import {
  type ClipboardPreviewMode,
  type ClipboardPreviewState,
  showClipboardPreview,
} from "@/commands";
import { TAURI_EVENT } from "@/constants/events";
import { isImagePreviewItem } from "@/constants/imagePreview";
import { WINDOW_LABEL } from "@/constants/windows";
import { useKeyboardEvent } from "@/hooks/useKeyboardEvent";
import { useTauriListen } from "@/hooks/useTauriListen";
import { settingsState } from "@/stores/settings";
import type { ClipboardItem } from "@/types/clipboard";
import { log } from "@/utils/log";
import {
  clearHoverTimer,
  closeClipboardPreviewSilently,
  HOVER_DELAY_MS,
  HOVER_HIDE_BUFFER_MS,
  isEditableEventTarget,
  isSpaceKey,
  type PreviewSession,
  type PreviewTrigger,
  SPACE_HOLD_THRESHOLD_MS,
  type UseClipboardPreviewControllerOptions,
  type WindowVisibilityPayload,
} from "./previewController";

const KEYBOARD_PREVIEW_MAX_FRAMES = 36;
const KEYBOARD_PREVIEW_STABLE_FRAMES = 2;
const KEYBOARD_PREVIEW_RECT_EPSILON = 0.5;

interface PreviewRectSnapshot {
  left: number;
  top: number;
  width: number;
  height: number;
}

interface KeyboardPreviewTarget {
  frames: number;
  item: ClipboardItem;
  lastRect: PreviewRectSnapshot | null;
  stableFrames: number;
}

/**
 * 管理剪贴板预览的 hover / keyboard 生命周期和窗口隐藏兜底。
 */
export function useClipboardPreviewController(
  options: UseClipboardPreviewControllerOptions,
) {
  const { getActiveItem, itemElementMapRef, onHoverSelect } = options;
  const [previewSession, setPreviewSession] = useState<PreviewSession | null>(
    null,
  );
  const hoverTimerRef = useRef<number | null>(null);
  const hoverHideTimerRef = useRef<number | null>(null);
  const clipboardWindowVisibleRef = useRef(true);
  const previewSessionRef = useRef<PreviewSession | null>(null);
  const previewOpenRequestIdRef = useRef(0);
  const previewMoveFrameRef = useRef<number | null>(null);
  const previewMoveTargetRef = useRef<{
    item: ClipboardItem;
    pointerY: number;
  } | null>(null);
  const keyboardPreviewFrameRef = useRef<number | null>(null);
  const keyboardPreviewTargetRef = useRef<KeyboardPreviewTarget | null>(null);
  const pendingHoverTargetRef = useRef<{
    item: ClipboardItem;
    pointerY: number;
  } | null>(null);
  const spaceDownAtRef = useRef<number | null>(null);
  const spaceConsumedByToggleOffRef = useRef(false);
  const settingsSnapshot = useSnapshot(settingsState);
  const previewSettings = settingsSnapshot.clipboard.preview;

  useEffect(() => {
    if (!previewSettings.hoverEnabled && previewSession?.trigger === "hover") {
      clearHoverTimer(hoverTimerRef);
      clearHoverTimer(hoverHideTimerRef);
      previewSessionRef.current = null;
      setPreviewSession(null);
      closeClipboardPreviewSilently("hoverDisabled");
      return;
    }

    if (
      !previewSettings.spaceEnabled &&
      previewSession?.trigger === "keyboard"
    ) {
      clearHoverTimer(hoverTimerRef);
      clearHoverTimer(hoverHideTimerRef);
      previewSessionRef.current = null;
      setPreviewSession(null);
      closeClipboardPreviewSilently("spaceDisabled");
    }
  }, [
    previewSettings.hoverEnabled,
    previewSettings.spaceEnabled,
    previewSession?.trigger,
  ]);

  useEffect(() => {
    return () => {
      clearHoverTimer(hoverTimerRef);
      clearHoverTimer(hoverHideTimerRef);
      pendingHoverTargetRef.current = null;
      if (keyboardPreviewFrameRef.current !== null) {
        window.cancelAnimationFrame(keyboardPreviewFrameRef.current);
        keyboardPreviewFrameRef.current = null;
      }
      keyboardPreviewTargetRef.current = null;
      if (previewMoveFrameRef.current !== null) {
        window.cancelAnimationFrame(previewMoveFrameRef.current);
        previewMoveFrameRef.current = null;
        previewMoveTargetRef.current = null;
      }
    };
  }, []);

  const handleWindowVisibility = (event: {
    payload: WindowVisibilityPayload;
  }) => {
    if (event.payload.label !== WINDOW_LABEL.CLIPBOARD) return;

    clipboardWindowVisibleRef.current = event.payload.visible;
    if (event.payload.visible) return;

    closePreview("windowHidden");
  };

  useTauriListen(TAURI_EVENT.WINDOW_VISIBILITY, handleWindowVisibility);

  /**
   * 同步来自 Rust 的预览状态广播（按请求顺序到达）：
   * - `null` 表示预览已关闭，递增 requestId 屏蔽在途旧响应并清理本地会话；
   * - 非空 Quick-Look 状态在关闭事件与新打开并发交错时恢复本地会话，保证 Esc 等快捷键始终一致。
   */
  const handlePreviewUpdated = (event: {
    payload: ClipboardPreviewState | null;
  }) => {
    const state = event.payload;

    if (state === null) {
      previewOpenRequestIdRef.current += 1;

      if (!previewSessionRef.current) return;

      cancelHoverPreview();
      cancelHoverHide();
      cancelPreviewMoveFrame();
      cancelKeyboardPreviewFrame();
      spaceDownAtRef.current = null;
      commitPreviewSession(null);
      return;
    }

    if (state.mode === "quickLook" && !previewSessionRef.current) {
      commitPreviewSession({ itemId: state.itemId, trigger: "quickLook" });
    }
  };

  useTauriListen<ClipboardPreviewState | null>(
    TAURI_EVENT.PREVIEW_UPDATED,
    handlePreviewUpdated,
  );

  const handleWindowBlur = () => {
    if (!previewSessionRef.current) return;

    closePreview("windowBlur");
  };

  useEventListener("blur", handleWindowBlur, { target: window });

  const handleWindowResize = () => {
    closePreview("windowResize");
  };

  useEventListener("resize", handleWindowResize, { target: window });

  /**
   * 关闭预览窗口并清理本地预览会话。
   */
  const closePreview = (reason: string) => {
    previewOpenRequestIdRef.current += 1;
    cancelHoverPreview();
    cancelHoverHide();
    cancelPreviewMoveFrame();
    cancelKeyboardPreviewFrame();
    spaceDownAtRef.current = null;
    commitPreviewSession(null);
    closeClipboardPreviewSilently(reason);
  };

  /**
   * 卡片指针进入：Quick-Look 激活时不抢占焦点/选中；keyboard 预览重定向；hover 预览按延迟打开。
   */
  const handleItemPointerEnter = (
    item: ClipboardItem,
    event: ReactPointerEvent<HTMLDivElement>,
  ) => {
    if (previewSessionRef.current?.trigger === "quickLook") return;

    const pointerY = event.clientY;

    onHoverSelect(item.id);

    if (!clipboardWindowVisibleRef.current) return;
    if (previewSessionRef.current?.trigger === "keyboard") {
      cancelHoverPreview();
      cancelHoverHide();

      if (previewSessionRef.current.itemId === item.id) {
        cancelKeyboardPreviewFrame();
        return;
      }

      scheduleKeyboardPreviewMove(item);
      return;
    }
    if (!previewSettings.hoverEnabled) return;

    cancelHoverPreview();
    cancelHoverHide();
    pendingHoverTargetRef.current = { item, pointerY };

    if (previewSessionRef.current?.trigger === "hover") {
      if (previewSessionRef.current.itemId === item.id) return;

      void openPreviewForItem(item, "hover", pointerY);
      return;
    }

    hoverTimerRef.current = window.setTimeout(() => {
      hoverTimerRef.current = null;

      if (!clipboardWindowVisibleRef.current) return;
      if (!settingsState.clipboard.preview.hoverEnabled) return;

      const target = pendingHoverTargetRef.current;

      if (!target || target.item.id !== item.id) return;

      void openPreviewForItem(target.item, "hover", target.pointerY);
    }, HOVER_DELAY_MS[previewSettings.hoverDelayMs]);
  };

  /**
   * Hover 预览打开后，同一卡片内移动鼠标会持续重定向锚点和预览卡片。
   */
  const handleItemPointerMove = (
    item: ClipboardItem,
    event: ReactPointerEvent<HTMLDivElement>,
  ) => {
    const pointerY = event.clientY;

    if (hoverTimerRef.current !== null) {
      pendingHoverTargetRef.current = { item, pointerY };
    }

    if (previewSessionRef.current?.trigger !== "hover") return;
    if (previewSessionRef.current.itemId !== item.id) return;

    previewMoveTargetRef.current = {
      item,
      pointerY,
    };

    if (previewMoveFrameRef.current !== null) return;

    previewMoveFrameRef.current = window.requestAnimationFrame(() => {
      previewMoveFrameRef.current = null;

      const target = previewMoveTargetRef.current;
      previewMoveTargetRef.current = null;

      if (!target) return;
      if (previewSessionRef.current?.trigger !== "hover") return;
      if (previewSessionRef.current.itemId !== target.item.id) return;

      void openPreviewForItem(target.item, "hover", target.pointerY);
    });
  };

  /**
   * Hover 离开单个卡片时进入准备隐藏状态；进入新卡片会取消隐藏。
   */
  const handleItemPointerLeave = () => {
    scheduleHoverHide("itemPointerLeave");
  };

  /**
   * 指针离开列表区域时结束 hover preview，卡片间移动只做 retarget。
   */
  const handlePreviewAreaPointerLeave = () => {
    scheduleHoverHide("hoverAreaLeave");
  };

  /**
   * 指针离开当前 document/window 时兜底关闭，避免 webview 边界漏掉元素级 leave。
   */
  const handleDocumentPointerOut = (event: PointerEvent) => {
    if (event.relatedTarget !== null) return;

    scheduleHoverHide("documentPointerOut");
  };

  useEventListener("pointerout", handleDocumentPointerOut, {
    target: document,
  });

  /**
   * 浏览器取消后续指针事件时关闭 hover preview，避免预览残留。
   */
  const handleDocumentPointerCancel = () => {
    scheduleHoverHide("documentPointerCancel");
  };

  useEventListener("pointercancel", handleDocumentPointerCancel, {
    target: document,
  });

  /**
   * Space 按下：图片条目切换全尺寸 Quick-Look（短按保持、长按松开关闭）；
   * 文本与多文件条目沿用按住预览。输入控件内保持原生空格输入。
   */
  const handlePreviewSpaceDown = (event: KeyboardEvent) => {
    if (isEditableEventTarget(event)) return;

    event.preventDefault();

    if (event.repeat) return;

    const activeItem = getActiveItem();

    if (!activeItem) return;

    if (
      previewSessionRef.current?.trigger === "quickLook" &&
      (!isImagePreviewItem(activeItem) ||
        previewSessionRef.current.itemId === activeItem.id)
    ) {
      spaceConsumedByToggleOffRef.current = true;
      closePreview("spaceToggleOff");
      return;
    }

    if (!previewSettings.spaceEnabled) return;

    if (isImagePreviewItem(activeItem)) {
      spaceConsumedByToggleOffRef.current = false;
      spaceDownAtRef.current = Date.now();
      cancelHoverPreview();
      cancelHoverHide();
      void openPreviewForItem(activeItem, "quickLook");
      return;
    }

    spaceConsumedByToggleOffRef.current = false;
    spaceDownAtRef.current = null;
    cancelHoverPreview();
    cancelHoverHide();
    void openPreviewForItem(activeItem, "keyboard");
  };

  /**
   * Space 松开：普通按住预览直接关闭；图片 Quick-Look 仅在长按时松开关闭，短按保持打开。
   */
  const handlePreviewSpaceUp = (event: KeyboardEvent) => {
    if (!isSpaceKey(event)) return;
    if (isEditableEventTarget(event)) return;

    if (spaceConsumedByToggleOffRef.current) {
      spaceConsumedByToggleOffRef.current = false;
      event.preventDefault();
      return;
    }

    if (previewSessionRef.current?.trigger === "quickLook") {
      event.preventDefault();
      const spaceDownAt = spaceDownAtRef.current;
      spaceDownAtRef.current = null;

      if (
        spaceDownAt !== null &&
        Date.now() - spaceDownAt >= SPACE_HOLD_THRESHOLD_MS
      ) {
        closePreview("spaceRelease");
      }
      return;
    }

    if (previewSessionRef.current?.trigger !== "keyboard") return;

    event.preventDefault();
    closePreview("spaceUp");
  };

  useKeyboardEvent("keyup", handlePreviewSpaceUp);

  /**
   * 点击图片卡片预览图标时开关全尺寸 Quick-Look（不依赖 `spaceEnabled`）。
   */
  const handleToggleImageQuickLook = (item: ClipboardItem) => {
    if (!isImagePreviewItem(item)) return;

    if (
      previewSessionRef.current?.trigger === "quickLook" &&
      previewSessionRef.current.itemId === item.id
    ) {
      closePreview("quickLookButtonToggleOff");
      return;
    }

    cancelHoverPreview();
    cancelHoverHide();
    spaceDownAtRef.current = null;
    spaceConsumedByToggleOffRef.current = false;
    void openPreviewForItem(item, "quickLook");
  };

  /**
   * 方向键移动到新 active item 时同步预览：Quick-Look 在图片间即时切换，切到非图片项时收起。
   */
  const handleKeyboardPreviewMove = (item: ClipboardItem) => {
    if (previewSessionRef.current?.trigger === "quickLook") {
      if (isImagePreviewItem(item)) {
        void openPreviewForItem(item, "quickLook");
        return;
      }

      closePreview("navigateNonImage");
      return;
    }

    if (previewSessionRef.current?.trigger !== "keyboard") return;

    scheduleKeyboardPreviewMove(item);
  };

  /**
   * 取消等待中的 hover preview。
   */
  const cancelHoverPreview = () => {
    clearHoverTimer(hoverTimerRef);
    pendingHoverTargetRef.current = null;
  };

  /**
   * 滚动列表时关闭 hover preview，保留 keyboard preview。
   */
  const closeHoverPreviewForScroll = () => {
    if (previewSession?.trigger === "hover") {
      closePreview("scroll");
      return;
    }

    cancelHoverPreview();
  };

  /**
   * 打开或重定向指定条目的预览 overlay。
   */
  const openPreviewForItem = async (
    item: ClipboardItem,
    trigger: PreviewTrigger,
    pointerY?: number,
  ) => {
    if (!clipboardWindowVisibleRef.current) return;

    const element = itemElementMapRef.current.get(item.id);
    const rect = element?.getBoundingClientRect();
    const anchor =
      rect && rect.width > 0 && rect.height > 0
        ? {
            height: rect.height,
            left: rect.left,
            pointerY,
            top: rect.top,
            width: rect.width,
          }
        : trigger === "quickLook"
          ? {
              height: 1,
              left: 0,
              top: 0,
              width: 1,
            }
          : null;

    if (!anchor) return;

    const mode: ClipboardPreviewMode =
      trigger === "quickLook" ? "quickLook" : "popover";
    const requestId = previewOpenRequestIdRef.current + 1;
    previewOpenRequestIdRef.current = requestId;
    commitPreviewSession({ itemId: item.id, trigger });

    try {
      if (!clipboardWindowVisibleRef.current) return;

      const state = await showClipboardPreview(item.id, anchor, mode);

      if (requestId !== previewOpenRequestIdRef.current) return;
      if (!state || !clipboardWindowVisibleRef.current) {
        closePreview("previewShowSuppressed");
      }
    } catch (error) {
      if (requestId === previewOpenRequestIdRef.current) {
        log.error("show clipboard preview failed", { error, trigger });
        commitPreviewSession(null);
      }
      return;
    }
  };

  /**
   * 取消等待中的 hover 隐藏缓冲。
   */
  const cancelHoverHide = () => {
    clearHoverTimer(hoverHideTimerRef);
  };

  /**
   * 结束 hover preview；keyboard preview 不受指针离开影响。
   */
  const closeHoverPreview = (reason: string) => {
    cancelHoverPreview();
    cancelHoverHide();

    if (previewSessionRef.current?.trigger !== "hover") return;

    closePreview(reason);
  };

  /**
   * 鼠标离开剪贴板项后进入准备隐藏状态，短时间内进入新项会取消隐藏。
   */
  const scheduleHoverHide = (reason: string) => {
    cancelHoverPreview();
    cancelHoverHide();

    if (previewSessionRef.current?.trigger !== "hover") return;

    hoverHideTimerRef.current = window.setTimeout(() => {
      hoverHideTimerRef.current = null;
      closeHoverPreview(reason);
    }, HOVER_HIDE_BUFFER_MS);
  };

  /**
   * 取消等待中的 mousemove retarget 帧。
   */
  function cancelPreviewMoveFrame() {
    if (previewMoveFrameRef.current === null) return;

    window.cancelAnimationFrame(previewMoveFrameRef.current);
    previewMoveFrameRef.current = null;
    previewMoveTargetRef.current = null;
    pendingHoverTargetRef.current = null;
  }

  /**
   * 方向键会先触发虚拟列表滚动，等待目标卡片位置稳定后再重定向预览。
   */
  function scheduleKeyboardPreviewMove(item: ClipboardItem) {
    cancelKeyboardPreviewFrame();
    keyboardPreviewTargetRef.current = {
      frames: 0,
      item,
      lastRect: null,
      stableFrames: 0,
    };
    requestKeyboardPreviewFrame();
  }

  /**
   * 请求下一帧键盘预览位置采样。
   */
  function requestKeyboardPreviewFrame() {
    keyboardPreviewFrameRef.current = window.requestAnimationFrame(
      handleKeyboardPreviewFrame,
    );
  }

  /**
   * 等待目标卡片 DOMRect 在滚动后稳定，再用最新位置打开预览。
   */
  function handleKeyboardPreviewFrame() {
    keyboardPreviewFrameRef.current = null;

    const target = keyboardPreviewTargetRef.current;

    if (!target) return;

    if (previewSessionRef.current?.trigger !== "keyboard") {
      keyboardPreviewTargetRef.current = null;
      return;
    }

    target.frames += 1;

    const rect = resolveItemRect(target.item.id);

    if (!rect) {
      retryKeyboardPreviewFrame(target);
      return;
    }

    if (
      target.lastRect &&
      isPreviewRectStable(target.lastRect, rect, KEYBOARD_PREVIEW_RECT_EPSILON)
    ) {
      target.stableFrames += 1;
    } else {
      target.stableFrames = 0;
    }

    target.lastRect = rect;

    if (
      target.stableFrames >= KEYBOARD_PREVIEW_STABLE_FRAMES ||
      target.frames >= KEYBOARD_PREVIEW_MAX_FRAMES
    ) {
      keyboardPreviewTargetRef.current = null;
      void openPreviewForItem(target.item, "keyboard");
      return;
    }

    requestKeyboardPreviewFrame();
  }

  /**
   * 目标卡片尚未挂载或滚动仍在进行时继续等待，超过上限后放弃旧目标。
   */
  function retryKeyboardPreviewFrame(target: KeyboardPreviewTarget) {
    if (target.frames >= KEYBOARD_PREVIEW_MAX_FRAMES) {
      keyboardPreviewTargetRef.current = null;
      return;
    }

    requestKeyboardPreviewFrame();
  }

  /**
   * 取消等待中的键盘预览位置采样。
   */
  function cancelKeyboardPreviewFrame() {
    if (keyboardPreviewFrameRef.current !== null) {
      window.cancelAnimationFrame(keyboardPreviewFrameRef.current);
      keyboardPreviewFrameRef.current = null;
    }

    keyboardPreviewTargetRef.current = null;
  }

  /**
   * 读取列表项当前 DOMRect，并转成可比较的普通对象。
   */
  function resolveItemRect(id: string): PreviewRectSnapshot | null {
    const element = itemElementMapRef.current.get(id);
    const rect = element?.getBoundingClientRect();

    if (!rect || rect.width <= 0 || rect.height <= 0) return null;

    return {
      height: rect.height,
      left: rect.left,
      top: rect.top,
      width: rect.width,
    };
  }

  /**
   * 同步预览会话 state 与 ref，供 hover 定时器和快速切换时读取最新会话。
   */
  function commitPreviewSession(session: PreviewSession | null) {
    previewSessionRef.current = session;
    setPreviewSession(session);
  }

  return {
    closeHoverPreviewForScroll,
    closePreview,
    handleItemPointerEnter,
    handleItemPointerLeave,
    handleItemPointerMove,
    handleKeyboardPreviewMove,
    handlePreviewAreaPointerLeave,
    handlePreviewSpaceDown,
    handleToggleImageQuickLook,
    previewSession,
  };
}

/**
 * 判断两帧 DOMRect 是否已经稳定，避免 smooth scroll 中途采样旧坐标。
 */
function isPreviewRectStable(
  prev: PreviewRectSnapshot,
  next: PreviewRectSnapshot,
  epsilon: number,
) {
  return (
    Math.abs(prev.left - next.left) <= epsilon &&
    Math.abs(prev.top - next.top) <= epsilon &&
    Math.abs(prev.width - next.width) <= epsilon &&
    Math.abs(prev.height - next.height) <= epsilon
  );
}

/**
 * 判断 Space 键。
 */
export { isSpaceKey } from "./previewController";
