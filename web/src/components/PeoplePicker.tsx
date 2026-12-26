import { useMemo, useState } from "react";
import { Check, Search, X } from "lucide-react";

import type { Member } from "../api/client";
import { matches } from "../lib/format";
import { Avatar, inputBase } from "./ui";

/** 부서원 여러 명 고르기: 이름·ID 검색 + 체크, 그룹 단위로 한꺼번에. */
export function PeoplePicker({
  members,
  value,
  onChange,
  label,
}: {
  members: Member[];
  value: string[];
  onChange: (ids: string[]) => void;
  label: string;
}) {
  const [q, setQ] = useState("");
  const chosen = useMemo(() => new Set(value), [value]);
  const groups = useMemo(
    () => [...new Set(members.map((m) => m.group).filter(Boolean))].sort((a, b) => a.localeCompare(b, "ko")),
    [members],
  );
  const shown = members.filter((m) => matches(q, m.name, m.id, m.group));
  const byId = new Map(members.map((m) => [m.id, m]));

  const toggle = (id: string) => onChange(chosen.has(id) ? value.filter((x) => x !== id) : [...value, id]);
  const toggleGroup = (g: string) => {
    const ids = members.filter((m) => m.group === g).map((m) => m.id);
    const allIn = ids.every((id) => chosen.has(id));
    onChange(allIn ? value.filter((x) => !ids.includes(x)) : [...new Set([...value, ...ids])]);
  };

  return (
    <div className="overflow-hidden rounded-xl ring-1 ring-zinc-200">
      <div className="space-y-2.5 bg-zinc-50/70 p-3">
        <div className="flex flex-wrap gap-1.5">
          {value.length === 0 && <span className="text-[13px] text-zinc-400">아직 고른 사람이 없어요</span>}
          {value.map((id) => (
            <span
              key={id}
              className="inline-flex items-center gap-1 rounded-full bg-white py-0.5 pr-1 pl-0.5 text-[13px] font-medium shadow-xs ring-1 ring-zinc-200"
            >
              <Avatar name={byId.get(id)?.name ?? id} size="sm" />
              {byId.get(id)?.name ?? id}
              <button
                type="button"
                aria-label={`${byId.get(id)?.name ?? id} 빼기`}
                onClick={() => toggle(id)}
                className="inline-flex h-5 w-5 items-center justify-center rounded-full text-zinc-400 hover:bg-zinc-100 hover:text-zinc-800"
              >
                <X size={13} />
              </button>
            </span>
          ))}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative w-full sm:w-60">
            <Search
              size={15}
              className="pointer-events-none absolute top-1/2 left-3 -tranzinc-y-1/2 text-zinc-400"
            />
            <input
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder={`${label} 찾기 (이름·ID)`}
              className={inputBase + " h-9 w-full pl-9"}
            />
          </div>
          {groups.map((g) => {
            const ids = members.filter((m) => m.group === g).map((m) => m.id);
            const allIn = ids.every((id) => chosen.has(id));
            return (
              <button
                key={g}
                type="button"
                onClick={() => toggleGroup(g)}
                className={`inline-flex h-7 items-center gap-1 rounded-full px-3 text-[13px] font-medium transition ${allIn ? "bg-brand-600 text-white" : "bg-white text-zinc-600 ring-1 ring-zinc-200 hover:bg-zinc-100"}`}
              >
                {allIn && <Check size={13} strokeWidth={3} />}
                {g} <span className={allIn ? "text-brand-100" : "text-zinc-400"}>{ids.length}</span>
              </button>
            );
          })}
          {value.length > 0 && (
            <button
              type="button"
              onClick={() => onChange([])}
              className="text-[13px] text-zinc-500 hover:text-zinc-900"
            >
              모두 빼기
            </button>
          )}
        </div>
      </div>
      <ul className="grid max-h-56 grid-cols-2 gap-0.5 overflow-y-auto border-t border-zinc-200 bg-white p-1.5 sm:grid-cols-3 md:grid-cols-4">
        {shown.map((m) => {
          const on = chosen.has(m.id);
          return (
            <li key={m.id}>
              <label
                className={`flex cursor-pointer items-center gap-2 rounded-lg px-2 py-1.5 text-sm transition ${on ? "bg-brand-50" : "hover:bg-zinc-50"}`}
              >
                <input
                  type="checkbox"
                  checked={on}
                  onChange={() => toggle(m.id)}
                  className="h-4 w-4 rounded accent-brand-600"
                />
                <span className="truncate">
                  <span className={on ? "font-medium text-brand-900" : ""}>{m.name}</span>{" "}
                  <span className="text-xs text-zinc-400">{m.id}</span>
                </span>
              </label>
            </li>
          );
        })}
        {shown.length === 0 && <li className="px-2 py-1.5 text-sm text-zinc-400">찾는 사람이 없어요</li>}
      </ul>
    </div>
  );
}
