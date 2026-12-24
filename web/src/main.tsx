import { lazy, StrictMode, Suspense } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter, Route, Routes } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

import "./index.css";
import { Layout } from "./components/Layout";
import { HomePage } from "./pages/HomePage";
import { SseSpikePage } from "./pages/SseSpikePage";
import { NotFoundPage } from "./pages/NotFoundPage";

// 편집기(TipTap)는 무거워서 그 화면을 열 때만 불러온다.
const PasteSpikePage = lazy(() =>
  import("./pages/PasteSpikePage").then((m) => ({ default: m.PasteSpikePage })),
);

const loading = <p className="text-sm text-slate-500">불러오는 중…</p>;

const queryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: 1, refetchOnWindowFocus: true, staleTime: 10_000 },
  },
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <Routes>
          <Route element={<Layout />}>
            <Route index element={<HomePage />} />
            <Route
              path="spike/paste"
              element={
                <Suspense fallback={loading}>
                  <PasteSpikePage />
                </Suspense>
              }
            />
            <Route path="spike/sse" element={<SseSpikePage />} />
            <Route path="*" element={<NotFoundPage />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
);
