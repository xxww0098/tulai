import { isDoubaoAccount, isGeminiAccount, isJimengAccount, isQwenAccount } from "@/lib/accountQuota";
import { Browser } from "@/lib/ipc";
import type { BrowserRowDTO } from "@/mygo";

export type PlatformSyncKind = "doubao" | "gemini" | "jimeng" | "qwen";

export const PLATFORM_SYNC_SPECS: Record<
  PlatformSyncKind,
  {
    filter: (row: BrowserRowDTO) => boolean;
    start: (ids: number[]) => Promise<void>;
    stop: () => Promise<unknown>;
    singleToast: (name: string) => string;
    multiToast: (count: number) => string;
    errTitle: string;
  }
> = {
  qwen: {
    filter: isQwenAccount,
    start: (ids) => Browser.syncQwenStatus(ids),
    stop: () => Browser.stopSyncQwenStatus(),
    singleToast: (name) => `正在同步「${name}」的千问积分与刷新状态`,
    multiToast: (n) => `已开始同步 ${n} 个千问账号的积分、刷新时间与并发上限`,
    errTitle: "无法同步千问状态",
  },
  doubao: {
    filter: isDoubaoAccount,
    start: (ids) => Browser.syncAccountStatus(ids),
    stop: () => Browser.stopSyncAccountStatus(),
    singleToast: (name) => `正在同步「${name}」的豆包订阅与限额状态`,
    multiToast: (n) => `已开始同步 ${n} 个豆包账号的订阅方案与实时限额状态`,
    errTitle: "无法同步豆包状态",
  },
  gemini: {
    filter: isGeminiAccount,
    start: (ids) => Browser.syncGeminiStatus(ids),
    stop: () => Browser.stopSyncGeminiStatus(),
    singleToast: (name) => `正在同步「${name}」的 Gemini 剩余额度与账号状态`,
    multiToast: (n) => `已开始同步 ${n} 个 Gemini 账号的剩余额度、刷新时间与套餐`,
    errTitle: "无法同步 Gemini 状态",
  },
  jimeng: {
    filter: isJimengAccount,
    start: (ids) => Browser.syncJimengStatus(ids),
    stop: () => Browser.stopSyncJimengStatus(),
    singleToast: (name) => `正在同步「${name}」的即梦积分与用户名`,
    multiToast: (n) => `已开始同步 ${n} 个即梦账号的实时积分、会员状态与用户名`,
    errTitle: "无法同步即梦状态",
  },
};
