"use client";

import { useState } from "react";

import { cleanUpDictation, DEFAULT_DICTATION_PROMPT, dictationCleanup, transcriptionConfig } from "@/lib/ai";
import { api } from "@/lib/api";
import { silentWav16k } from "@/lib/audio-wav";
import type { AppSettings } from "@/lib/notes-context";
import { useNotes } from "@/lib/notes-context";
import {
  Button,
  cx,
  errorText,
  SettingGroup,
  SettingItem,
  SettingsPage,
  StatusText,
  TextSetting,
  ToggleSetting,
  useIsMobileSettings,
  type Status,
} from "./ui";

// Spoken like a quick memo: fillers, a repeat, a self-correction.
const CLEANUP_SAMPLE =
  "ähm also ich wollte noch, äh, kurz notieren dass wir das Meeting am Montag, nein, am Dienstag machen und, ähm, die die Folien noch fertig machen müssen";

export function AISettings() {
  const { settings, updateSettings } = useNotes();
  const [testing, setTesting] = useState(false);
  const [status, setStatus] = useState<Status | null>(null);
  const [voiceTesting, setVoiceTesting] = useState(false);
  const [voiceStatus, setVoiceStatus] = useState<Status | null>(null);
  const voice = transcriptionConfig(settings);
  const cleanup = dictationCleanup(settings);
  const [cleanupTesting, setCleanupTesting] = useState(false);
  const [cleanupStatus, setCleanupStatus] = useState<Status | null>(null);
  const mobile = useIsMobileSettings();
  const customPrompt = settings.aiCleanupPrompt.trim() !== "";

  // A result is only meaningful for the values it was produced with.
  const update = (patch: Partial<AppSettings>) => {
    setStatus(null);
    setVoiceStatus(null);
    setCleanupStatus(null);
    updateSettings(patch);
  };

  // The cleanup over a sample memo, with the prompt as it stands.
  const testCleanup = async () => {
    if (!cleanup) return;
    setCleanupTesting(true);
    setCleanupStatus(null);
    try {
      const out = await cleanUpDictation(cleanup, CLEANUP_SAMPLE);
      setCleanupStatus(out ? { tone: "ok", text: `“${out}”` } : { tone: "error", text: "The model returned nothing." });
    } catch (err) {
      setCleanupStatus({ tone: "error", text: errorText(err, "Cleanup failed.") });
    }
    setCleanupTesting(false);
  };

  const test = async () => {
    setTesting(true);
    setStatus(null);
    try {
      const result = await api.testAI({
        baseUrl: settings.aiBaseUrl,
        apiKey: settings.aiApiKey,
        model: settings.aiModel,
      });
      setStatus(
        result.ok
          ? { tone: "ok", text: "Connection works." }
          : { tone: "error", text: result.error ?? "Connection failed." },
      );
    } catch (err) {
      setStatus({ tone: "error", text: errorText(err, "Connection failed.") });
    }
    setTesting(false);
  };

  // A real transcription request with a second of silence: it checks the
  // address (as the Nexote server sees it), the key and the model at once.
  // A server that unloads idle models may take a few seconds to answer.
  const testVoice = async () => {
    if (!voice) return;
    setVoiceTesting(true);
    setVoiceStatus(null);
    try {
      await api.transcribeAudio(voice, silentWav16k(), "voice-memo.wav");
      setVoiceStatus({ tone: "ok", text: "Transcription works." });
    } catch (err) {
      setVoiceStatus({ tone: "error", text: errorText(err, "Transcription failed.") });
    }
    setVoiceTesting(false);
  };

  return (
    <SettingsPage title="AI">
      <SettingGroup
        heading="Connection"
        description="Any OpenAI-compatible API works: OpenAI, OpenRouter, Ollama, LM Studio. The AI button appears once a base URL is set."
      >
        <TextSetting
          name="Base URL"
          description="For example https://api.openai.com/v1 or http://localhost:11434/v1"
          technical
          value={settings.aiBaseUrl}
          onChange={(v) => update({ aiBaseUrl: v })}
          placeholder="https://api.openai.com/v1"
        />
        <TextSetting
          name="API key"
          description="Not needed for local servers such as Ollama."
          type="password"
          technical
          value={settings.aiApiKey}
          onChange={(v) => update({ aiApiKey: v })}
          placeholder="sk-…"
        />
        <TextSetting
          name="Model"
          description="For example gpt-4o-mini or llama3.2"
          technical
          value={settings.aiModel}
          onChange={(v) => update({ aiModel: v })}
          placeholder="gpt-4o-mini"
        />
        <SettingItem
          name="Test connection"
          description={status ? <StatusText status={status} /> : "Send a short request with these settings."}
        >
          <Button onClick={() => void test()} disabled={testing || !settings.aiBaseUrl.trim()}>
            {testing ? "Testing…" : "Test"}
          </Button>
        </SettingItem>
      </SettingGroup>

      <SettingGroup
        heading="Voice memos"
        description="Recordings in quick notes and threads become text through an endpoint with /v1/audio/transcriptions: OpenAI, Groq, or a speech-to-text server of your own such as speaches or whisper.cpp."
      >
        <TextSetting
          name="Base URL"
          description="Empty: the connection above. The Nexote server connects to this address — when it runs in Docker, use the machine's LAN or Tailscale address, not 127.0.0.1."
          technical
          value={settings.aiTranscribeBaseUrl}
          onChange={(v) => update({ aiTranscribeBaseUrl: v })}
          placeholder={settings.aiBaseUrl.trim() || "http://192.168.1.20:8000/v1"}
        />
        <TextSetting
          name="API key"
          description="Only sent to this base URL. With the base URL empty, the connection's key is used."
          type="password"
          technical
          value={settings.aiTranscribeApiKey}
          onChange={(v) => update({ aiTranscribeApiKey: v })}
          placeholder="Key of the speech-to-text server"
        />
        <TextSetting
          name="Transcription model"
          description="For example whisper-1 (OpenAI), whisper-large-v3 (Groq) or Systran/faster-whisper-small (speaches)."
          technical
          value={settings.aiTranscribeModel}
          onChange={(v) => update({ aiTranscribeModel: v })}
          placeholder="whisper-1"
        />
        <TextSetting
          name="Language"
          description="What you speak, as a two-letter code such as de or en. Empty: the model guesses, which is less reliable for short memos."
          technical
          value={settings.aiTranscribeLanguage}
          onChange={(v) => update({ aiTranscribeLanguage: v })}
          placeholder="auto"
        />
        <SettingItem
          name="Test transcription"
          description={voiceStatus ? <StatusText status={voiceStatus} /> : "Send a second of silence with these settings."}
        >
          <Button onClick={() => void testVoice()} disabled={voiceTesting || !voice}>
            {voiceTesting ? "Testing…" : "Test"}
          </Button>
        </SettingItem>
      </SettingGroup>

      <SettingGroup
        heading="Dictation cleanup"
        description="Like Wispr Flow: after a voice memo is transcribed, the model above rewrites it as a clean message — no ums or uhs, no false starts, proper punctuation — before it lands in the composer. Needs the connection above; without it, or if the cleanup fails, you get the raw transcript."
      >
        <ToggleSetting
          name="Clean up dictation"
          description={settings.aiBaseUrl.trim() ? "Run every voice memo through the prompt below." : "Set up the connection above first."}
          checked={settings.aiCleanupDictation}
          onChange={(v) => update({ aiCleanupDictation: v })}
        />
        <SettingItem
          name="Prompt"
          description={customPrompt ? "Your own prompt. The transcript follows it as the user message." : "The default prompt. Edit it to make it your own."}
          stacked
        >
          <textarea
            value={settings.aiCleanupPrompt || DEFAULT_DICTATION_PROMPT}
            // Back at the default text = the default (it follows updates).
            onChange={(e) => update({ aiCleanupPrompt: e.target.value.trim() === DEFAULT_DICTATION_PROMPT ? "" : e.target.value })}
            aria-label="Cleanup prompt"
            rows={mobile ? 10 : 9}
            spellCheck={false}
            disabled={!settings.aiCleanupDictation}
            className={cx(
              "w-full resize-y border bg-background font-mono text-foreground outline-none transition-[border-color,box-shadow] focus:border-primary/60 focus:ring-2 focus:ring-primary/20 disabled:opacity-50",
              mobile ? "rounded-lg border-border/80 px-3 py-2 text-[13px]" : "rounded-md border-border px-2.5 py-2 text-[12px]",
            )}
          />
          {customPrompt && (
            <div className="mt-2">
              <Button onClick={() => update({ aiCleanupPrompt: "" })}>Reset to default</Button>
            </div>
          )}
        </SettingItem>
        <SettingItem
          name="Test cleanup"
          description={cleanupStatus ? <StatusText status={cleanupStatus} /> : `Clean up a sample memo: “${CLEANUP_SAMPLE}”`}
        >
          <Button onClick={() => void testCleanup()} disabled={cleanupTesting || !cleanup}>
            {cleanupTesting ? "Testing…" : "Test"}
          </Button>
        </SettingItem>
      </SettingGroup>
    </SettingsPage>
  );
}
