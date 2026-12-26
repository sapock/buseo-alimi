import { useMemo, useState } from "react";

import type { Member } from "../api/client";
import { matches } from "../lib/format";
import { inputBase } from "./ui";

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
    <div className="space-y-2 rounded-lg border border-slate-200 bg-white p-3">
      <div className="flex flex-wrap gap-1.5">
        {value.length === 0 && <span className="text-sm text-slate-400">아직 고른 사람이 없어요</span>}
        {value.map((id) => (
          <span
            key={id}
            className="inline-flex items-center gap-1 rounded-full bg-blue-50 px-2 py-0.5 text-sm text-blue-800"
          >
            {byId.get(id)?.name ?? id}
            <button
              type="button"
              aria-label={`${byId.get(id)?.name ?? id} 빼기`}
              onClick={() => toggle(id)}
              className="text-blue-500 hover:text-blue-900"
            >
              ×
            </button>
          </span>
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder={`${label} 찾기 (이름·ID)`}
          className={inputBase + " max-w-60"}
        />
        {groups.map((g) => {
          const ids = members.filter((m) => m.group === g).map((m) => m.id);
          const allIn = ids.every((id) => chosen.has(id));
          return (
            <button
              key={g}
              type="button"
              onClick={() => toggleGroup(g)}
              className={`rounded-full border px-2.5 py-0.5 text-sm ${allIn ? "border-blue-500 bg-blue-50 text-blue-800" : "border-slate-300 text-slate-600 hover:bg-slate-50"}`}
            >
              {g} {ids.length}
            </button>
          );
        })}
        {value.length > 0 && (
          <button type="button" onClick={() => onChange([])} className="text-sm text-slate-500 underline">
            모두 빼기
          </button>
        )}
      </div>
      <ul className="grid max-h-48 grid-cols-2 gap-x-3 overflow-y-auto sm:grid-cols-3 md:grid-cols-4">
        {shown.map((m) => (
          <li key={m.id}>
            <label className="flex cursor-pointer items-center gap-1.5 rounded px-1 py-0.5 text-sm hover:bg-slate-50">
              <input type="checkbox" checked={chosen.has(m.id)} onChange={() => toggle(m.id)} />
              <span className="truncate">
                {m.name} <span className="text-slate-400">{m.id}</span>
              </span>
            </label>
          </li>
        ))}
        {shown.length === 0 && <li className="text-sm text-slate-400">찾는 사람이 없어요</li>}
      </ul>
    </div>
  );
}
