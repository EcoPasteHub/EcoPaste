import { useEffect, useRef, useState } from "react";
import { useSnapshot } from "valtio";
import {
  type ClipboardPreviewPayload,
  type ClipboardPreviewState,
  getClipboardPreviewPayload,
} from "@/commands";
import { settingsState } from "@/stores/settings";
import { log } from "@/utils/log";
import { readCachedPayload, writeCachedPayload } from "./cache";
import { PREVIEW_EXIT_ANIMATION_MS } from "./constants";

/**
 * 保留退出动画期间的最后一帧 preview state，动画结束后再清空渲染树。
 */
export function usePreviewRenderState(
  previewState: ClipboardPreviewState | null,
) {
  const [renderState, setRenderState] = useState<ClipboardPreviewState | null>(
    null,
  );
  const exitTimerRef = useRef<number | null>(null);

  useEffect(() => {
    if (exitTimerRef.current !== null) {
      window.clearTimeout(exitTimerRef.current);
      exitTimerRef.current = null;
    }

    if (previewState) {
      setRenderState(previewState);
      return;
    }

    exitTimerRef.current = window.setTimeout(() => {
      setRenderState(null);
      exitTimerRef.current = null;
    }, PREVIEW_EXIT_ANIMATION_MS);

    return () => {
      if (exitTimerRef.current === null) return;

      window.clearTimeout(exitTimerRef.current);
      exitTimerRef.current = null;
    };
  }, [previewState]);

  return renderState;
}

export type PreviewPayloadStatus =
  | "idle"
  | "loading"
  | "ready"
  | "missing"
  | "error";

/**
 * 按预览状态加载 payload，并用 LRU cache 复用最近内容。
 */
export function usePreviewPayload(
  previewState: ClipboardPreviewState | null,
  resetToken = 0,
) {
  const [payload, setPayload] = useState<ClipboardPreviewPayload | null>(null);
  const [loadingItemId, setLoadingItemId] = useState<string | null>(null);
  const [resolvedItemId, setResolvedItemId] = useState<string | null>(null);
  const [status, setStatus] = useState<PreviewPayloadStatus>("idle");
  const latestRequestIdRef = useRef(0);
  const cacheRef = useRef(new Map<string, ClipboardPreviewPayload>());
  const { clipboard } = useSnapshot(settingsState);
  const redactSecrets = clipboard.sensitive.redactSecrets;

  // biome-ignore lint/correctness/useExhaustiveDependencies: resetToken 是销毁前清缓存的纯触发器。
  useEffect(() => {
    cacheRef.current.clear();
    latestRequestIdRef.current += 1;
    setLoadingItemId(null);
    setResolvedItemId(null);
    setStatus("idle");
    setPayload(null);
  }, [resetToken]);

  useEffect(() => {
    if (!previewState) {
      setLoadingItemId(null);
      return;
    }

    const state = previewState;
    let cancelled = false;
    latestRequestIdRef.current = state.requestId;

    const cached = readCachedPayload(
      cacheRef.current,
      state.itemId,
      redactSecrets,
    );
    if (cached) {
      setPayload(cached);
      setResolvedItemId(state.itemId);
      setStatus("ready");
      setLoadingItemId(null);
      return;
    }

    // 切到未缓存条目时先清掉旧 payload，避免新图加载期间或失败后继续展示上一张图。
    setPayload(null);
    setResolvedItemId(state.itemId);
    setStatus("loading");
    setLoadingItemId(state.itemId);

    async function loadPayload() {
      try {
        const nextPayload = await getClipboardPreviewPayload(state.itemId);

        if (cancelled || latestRequestIdRef.current !== state.requestId) {
          return;
        }

        if (!nextPayload) {
          setPayload(null);
          setResolvedItemId(state.itemId);
          setStatus("missing");
          setLoadingItemId(null);
          return;
        }

        // 图片文件暂时缺失或不可读时不写入缓存，切换条目后再切回可重新探测磁盘。
        if (nextPayload.imagePath === null || nextPayload.imageExists) {
          writeCachedPayload(cacheRef.current, nextPayload, redactSecrets);
        }
        setPayload(nextPayload);
        setResolvedItemId(state.itemId);
        setStatus("ready");
        setLoadingItemId(null);
      } catch (error) {
        if (cancelled || latestRequestIdRef.current !== state.requestId) {
          return;
        }

        log.error("load preview payload failed", error);
        setPayload(null);
        setResolvedItemId(state.itemId);
        setStatus("error");
        setLoadingItemId(null);
      }
    }

    void loadPayload();

    return () => {
      cancelled = true;
    };
  }, [previewState, redactSecrets]);

  return { loadingItemId, payload, resolvedItemId, status };
}
