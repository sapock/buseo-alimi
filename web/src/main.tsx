import { lazy, StrictMode, Suspense } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter, Navigate, Route, Routes } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

import "./index.css";
import { Layout } from "./components/Layout";
import { DashboardPage } from "./pages/DashboardPage";
import { HomePage } from "./pages/HomePage";
import { LoginPage } from "./pages/LoginPage";
import { NotFoundPage } from "./pages/NotFoundPage";
import { AdminLayout } from "./pages/admin/AdminLayout";
import { IdLoginsPage } from "./pages/admin/IdLoginsPage";
import { MembersPage } from "./pages/admin/MembersPage";
import { SseSpikePage } from "./pages/admin/SseSpikePage";
import { SystemPage } from "./pages/admin/SystemPage";
import { PostDetailPage } from "./pages/posts/PostDetailPage";
import { ArchivePage } from "./pages/posts/ArchivePage";
import { TrashPage } from "./pages/posts/PostListPage";
import { BackupPage } from "./pages/admin/BackupPage";
import { FeedbackPage } from "./pages/admin/FeedbackPage";

// 편집기(TipTap)는 무거워서 그 화면을 열 때만 불러온다.
const PasteSpikePage = lazy(() =>
  import("./pages/admin/PasteSpikePage").then((m) => ({ default: m.PasteSpikePage })),
);

const PostFormPage = lazy(() =>
  import("./pages/posts/PostFormPage").then((m) => ({ default: m.PostFormPage })),
);

const loading = <p className="text-sm text-zinc-500">불러오는 중…</p>;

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
            <Route path="login" element={<LoginPage />} />
            <Route
              path="posts/new"
              element={
                <Suspense fallback={loading}>
                  <PostFormPage />
                </Suspense>
              }
            />
            <Route
              path="posts/:id/edit"
              element={
                <Suspense fallback={loading}>
                  <PostFormPage />
                </Suspense>
              }
            />
            <Route path="posts/:id" element={<PostDetailPage />} />
            <Route path="trash" element={<TrashPage />} />
            <Route path="archive" element={<ArchivePage />} />
            <Route path="dashboard" element={<DashboardPage />} />
            <Route path="admin" element={<AdminLayout />}>
              <Route index element={<Navigate to="members" replace />} />
              <Route path="members" element={<MembersPage />} />
              <Route path="id-logins" element={<IdLoginsPage />} />
              <Route path="backup" element={<BackupPage />} />
              <Route path="feedback" element={<FeedbackPage />} />
              <Route path="system" element={<SystemPage />} />
              <Route
                path="paste"
                element={
                  <Suspense fallback={loading}>
                    <PasteSpikePage />
                  </Suspense>
                }
              />
              <Route path="sse" element={<SseSpikePage />} />
            </Route>
            {/* 0단계 주소로 들어와도 열리게 */}
            <Route path="spike/paste" element={<Navigate to="/admin/paste" replace />} />
            <Route path="spike/sse" element={<Navigate to="/admin/sse" replace />} />
            <Route path="*" element={<NotFoundPage />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
);
