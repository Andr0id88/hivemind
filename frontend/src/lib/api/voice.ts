import { service } from "./rpc";
export interface VoiceDevice { id: string; name: string; muted: boolean; available: boolean }
export interface VoiceEngine { binary: string; model: string; ready: boolean; captureReady: boolean }
export interface VoiceState { id: string; recording: boolean; transcribing: boolean; playing: boolean; seconds: number; level: number; peak: number; hasAudio: boolean; transcript: string; error: string }
export const voice = service("VoiceService");
