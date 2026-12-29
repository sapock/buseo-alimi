/**
 * 글자를 클립보드에 복사해요.
 * 공유PC 주소(http://IP)는 '보안 연결'이 아니라 navigator.clipboard가 없을 수 있어서,
 * 그때는 숨긴 입력 칸을 골라 execCommand('copy')로 복사해요.
 */
export async function copyText(text: string): Promise<boolean> {
  if (window.isSecureContext && navigator.clipboard) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // 아래 방법으로
    }
  }
  const ta = document.createElement("textarea");
  ta.value = text;
  ta.setAttribute("readonly", "");
  ta.style.position = "fixed";
  ta.style.opacity = "0";
  document.body.appendChild(ta);
  ta.select();
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch {
    ok = false;
  }
  ta.remove();
  return ok;
}
