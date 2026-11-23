import { http } from "./client";
import type { OfflineDownloadCapabilities } from "@/types/offline-download";
export interface Turn { role: "user" | "assistant"; text: string }
export interface RouteIDs { organize_id: string; strm_id: number }
export interface Identity {tmdb_id:string; media_type:string; title:string; year?:number}
interface Plan extends RouteIDs { media_type:string; local_group:string; work:Identity; account_id: number; path: string; library: string; name: string; steps: string[] }
export interface IngestOption extends Plan { account_name: string; capabilities: OfflineDownloadCapabilities }
export interface IngestPreview { token: string; plan: Plan; count: number; files: string[] | null }
export interface HistoryItem { task_id: string; name: string; path: string; status: string; message: string; receipt?: { status: string; message: string; steps?: { name: string; message: string; ai_review?: string }[] } }
export const assistantApi = {
  routes: () => http.get<IngestOption[]>("/admin/ai-assistant/routes"),
  history: () => http.get<HistoryItem[]>("/admin/ai-assistant/history"),
  chat(turns: Turn[], candidates?: { title: string; platform: string; destination?: string }[]) {
    return http.postWithTimeout<{ reply: string; query?: string; pick?: number; ingest?: boolean; year?: number; media_type?: string }>(
      "/admin/ai-assistant/chat", { turns, candidates }, 150_000,
    );
  },
  preview({organize_id,strm_id}: RouteIDs, link: string, passcode: string, work: Identity, resource:string) {
    return http.post<IngestPreview>("/admin/ai-assistant/preview", { route: {organize_id,strm_id}, link, passcode, tmdb_id:work.tmdb_id,media_type:work.media_type,resource });
  },
  confirm(token: string) {
    return http.post<{ task_id: string; status: string; message: string }>("/admin/ai-assistant/confirm", { token });
  },
};
