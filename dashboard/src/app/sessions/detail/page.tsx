"use client";

import { FormEvent, useEffect, useRef, useState, Suspense } from "react";
import { useSearchParams, useRouter } from "next/navigation";
import useSWR from "swr";
import Shell from "@/components/Shell";
import Badge from "@/components/Badge";
import { QRCodeCanvas } from "qrcode.react";
import { api, fetcher } from "@/lib/api";
import type { Session } from "@/lib/types";

type QRResp = { status: string; code: string; pair_code?: string; pair_error?: string };

export default function Page() {
  return (
    <Suspense fallback={null}>
      <SessionDetail />
    </Suspense>
  );
}

function SessionDetail() {
  const sp = useSearchParams();
  const router = useRouter();
  const name = sp.get("name") ?? "";

  useEffect(() => {
    if (!name) router.replace("/sessions");
  }, [name, router]);

  const { data: sess, mutate } = useSWR<Session>(
    name ? `/api/sessions/${name}` : null,
    fetcher,
    { refreshInterval: 2000 },
  );
  const { data: qr, mutate: mutateQR } = useSWR<QRResp>(
    name ? `/api/${name}/auth/qr` : null,
    fetcher,
    { refreshInterval: 2500 },
  );

  if (!name) return null;

  return (
    <Shell>
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-semibold">{name}</h1>
        {sess && <Badge status={sess.status} />}
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <Card title="Authentication">
          {qr?.code ? (
            <div className="flex flex-col items-center gap-3">
              <div className="bg-white p-4 rounded">
                <QRCodeCanvas value={qr.code} size={240} />
              </div>
              <p className="text-sm text-zinc-500">Scan with WhatsApp → Linked Devices.</p>
            </div>
          ) : sess?.status === "WORKING" ? (
            <p className="text-sm text-zinc-500">Session is connected as {sess.jid}.</p>
          ) : (
            <p className="text-sm text-zinc-500">No QR yet. Start the session first.</p>
          )}
          <PairCodeForm
            session={name}
            pairCode={qr?.pair_code}
            pairError={qr?.pair_error}
            onRefresh={() => mutateQR(fetcher<QRResp>(`/api/${name}/auth/qr`))}
          />
        </Card>

        <Card title="Send message">
          <SendForm session={name} onSent={() => mutate()} />
        </Card>
      </div>
    </Shell>
  );
}

function Card({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="border border-zinc-200 dark:border-zinc-800 rounded-lg p-5 bg-white dark:bg-zinc-900">
      <h2 className="font-medium mb-4">{title}</h2>
      {children}
    </div>
  );
}

function PairCodeForm({
  session,
  pairCode,
  pairError,
  onRefresh,
}: {
  session: string;
  pairCode?: string;
  pairError?: string;
  onRefresh: () => Promise<unknown>;
}) {
  const [phone, setPhone] = useState("");
  const [issued, setIssued] = useState<string | null>(null);
  const [trusted, setTrusted] = useState(true);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const genRef = useRef(0);
  const onRefreshRef = useRef(onRefresh);
  onRefreshRef.current = onRefresh;
  const displayed = trusted ? pairCode : (issued ?? pairCode);
  const errorMsg = err ?? (trusted ? pairError : undefined);

  useEffect(() => {
    if (trusted || !issued) return;
    const gen = genRef.current;
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout>;
    const tick = async () => {
      try {
        await onRefreshRef.current();
        if (cancelled || gen !== genRef.current) return;
        setTrusted(true);
        setIssued(null);
      } catch {
        if (!cancelled && gen === genRef.current) timer = setTimeout(tick, 2500);
      }
    };
    timer = setTimeout(tick, 2500);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [issued, trusted]);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const gen = ++genRef.current;
    setErr(null);
    setIssued(null);
    setTrusted(true);
    setBusy(true);
    try {
      const r = await api<{ code: string }>(`/api/${session}/auth/request-code`, {
        method: "POST",
        json: { phone },
      });
      if (gen !== genRef.current) return;
      setIssued(r.code);
      setTrusted(false);
      try {
        await onRefresh();
        if (gen !== genRef.current) return;
        setTrusted(true);
        setIssued(null);
      } catch {
        // Keep the issued code until a post-request poll succeeds.
      }
    } catch (e: unknown) {
      if (gen !== genRef.current) return;
      setIssued(null);
      setTrusted(true);
      setErr(e instanceof Error ? e.message : "failed");
    } finally {
      if (gen === genRef.current) setBusy(false);
    }
  }

  return (
    <form onSubmit={onSubmit} className="mt-4 border-t border-zinc-200 dark:border-zinc-800 pt-4">
      <div className="text-sm font-medium mb-2">Pair by phone</div>
      <div className="flex gap-2">
        <input
          className="flex-1 px-3 py-2 rounded border border-zinc-300 dark:border-zinc-700 bg-transparent"
          placeholder="6281234567890"
          value={phone}
          onChange={(e) => setPhone(e.target.value)}
        />
        <button
          disabled={busy}
          className="bg-zinc-900 dark:bg-zinc-100 text-white dark:text-zinc-900 px-3 py-2 rounded disabled:opacity-50"
        >
          Get code
        </button>
      </div>
      {displayed && <div className="mt-2 text-lg font-mono">{displayed}</div>}
      {errorMsg && <div className="mt-2 text-sm text-red-600">{errorMsg}</div>}
    </form>
  );
}

function SendForm({ session, onSent }: { session: string; onSent: () => void }) {
  const [chat, setChat] = useState("");
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [last, setLast] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    setLast(null);
    try {
      const r = await api<{ id: string }>("/api/sendText", {
        method: "POST",
        json: { session, chat_id: chat, text },
      });
      setLast(r.id);
      setText("");
      onSent();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "send failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={onSubmit} className="space-y-3">
      <input
        className="w-full px-3 py-2 rounded border border-zinc-300 dark:border-zinc-700 bg-transparent"
        placeholder="chat id (e.g. 112537404182586@lid, 628...@s.whatsapp.net, ...@g.us)"
        value={chat}
        onChange={(e) => setChat(e.target.value)}
      />
      <textarea
        className="w-full px-3 py-2 rounded border border-zinc-300 dark:border-zinc-700 bg-transparent h-24"
        placeholder="message"
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
      <button
        disabled={busy}
        className="bg-zinc-900 dark:bg-zinc-100 text-white dark:text-zinc-900 px-4 py-2 rounded disabled:opacity-50"
      >
        {busy ? "Sending..." : "Send"}
      </button>
      {last && <div className="text-xs text-zinc-500">Sent id: {last}</div>}
      {err && <div className="text-sm text-red-600">{err}</div>}
    </form>
  );
}
