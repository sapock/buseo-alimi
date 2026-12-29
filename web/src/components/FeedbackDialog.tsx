import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { CheckCircle2, MessageSquarePlus, X } from "lucide-react";

import { ApiError, send } from "../api/client";
import { Button, buttonClass, cx, inputClass, Notice } from "./ui";

/** 시범 운영 중 불편한 점·바라는 점을 관리자에게 보내는 창. 보던 화면 주소도 함께 보내요. */
export function FeedbackDialog({ onClose }: { onClose: () => void }) {
  const [msg, setMsg] = useState("");
  const m = useMutation({
    mutationFn: () =>
      send<{ id: number }>("POST", "/api/feedback", {
        message: msg,
        page: window.location.pathname + window.location.search,
      }),
  });
  return (
    <div
      className="fixed inset-0 z-30 flex items-start justify-center overflow-y-auto bg-zinc-900/40 p-4 sm:pt-24"
      onMouseDown={(e) => e.target === e.currentTarget && onClose()}
    >
      <div
        role="dialog"
        aria-label="의견 보내기"
        className="w-full max-w-lg rounded-2xl bg-white p-5 shadow-xl"
      >
        <div className="mb-3 flex items-start justify-between gap-3">
          <div>
            <h2 className="flex items-center gap-2 font-semibold">
              <MessageSquarePlus size={18} className="text-brand-600" /> 의견 보내기
            </h2>
            <p className="mt-0.5 text-[13px] text-zinc-500">
              불편한 점, 헷갈린 점, 있었으면 하는 기능을 편하게 적어 주세요. 관리자만 봐요.
            </p>
          </div>
          <button
            type="button"
            aria-label="닫기"
            onClick={onClose}
            className="text-zinc-400 hover:text-zinc-700"
          >
            <X size={18} />
          </button>
        </div>
        {m.isSuccess ? (
          <div className="space-y-4">
            <Notice tone="green" icon={<CheckCircle2 size={17} />}>
              보냈어요. 고마워요! 관리자가 확인하고 반영할게요.
            </Notice>
            <div className="text-right">
              <Button variant="primary" onClick={onClose}>
                닫기
              </Button>
            </div>
          </div>
        ) : (
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault();
              if (msg.trim()) m.mutate();
            }}
          >
            <textarea
              aria-label="의견 내용"
              autoFocus
              rows={6}
              maxLength={2000}
              className={cx(inputClass, "h-auto py-2.5 leading-relaxed")}
              placeholder="예: 목록에서 마감일 순서가 헷갈려요 / 글을 쓸 때 표가 깨져요(어떤 메일에서 붙였는지도 적어 주세요)"
              value={msg}
              onChange={(e) => setMsg(e.target.value)}
            />
            {m.error && (
              <Notice tone="red">{m.error instanceof ApiError ? m.error.message : String(m.error)}</Notice>
            )}
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs text-zinc-400">지금 보고 있는 화면 주소도 함께 보내요</span>
              <div className="flex gap-2">
                <button type="button" onClick={onClose} className={buttonClass("ghost")}>
                  취소
                </button>
                <Button type="submit" variant="primary" disabled={!msg.trim() || m.isPending}>
                  보내기
                </Button>
              </div>
            </div>
          </form>
        )}
      </div>
    </div>
  );
}
