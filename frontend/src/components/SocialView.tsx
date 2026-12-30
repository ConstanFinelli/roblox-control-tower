import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle,
  CalendarClock,
  CheckCircle2,
  Clock,
  Copy,
  ExternalLink,
  Film,
  FolderOpen,
  Image as ImageIcon,
  Inbox,
  Loader2,
  Music2,
  RefreshCw,
  Send,
  Trash2,
  Upload,
  Youtube,
} from 'lucide-react';
import {
  createSocialPost,
  deleteSocialAccount,
  deleteSocialPost,
  fetchProjectMarketingMedia,
  fetchSocialPosts,
  fetchSocialStatus,
  getTikTokOAuthUrl,
  getYouTubeOAuthUrl,
  publishSocialPost,
  updateSocialAccountProject,
  uploadSocialMedia,
} from '../api';
import type {
  CreateSocialPostRequest,
  ProjectMarketingFile,
  ProjectSummary,
  SocialPost,
  SocialStatusResponse,
} from '../types';

interface SocialViewProps {
  projects: ProjectSummary[];
  refreshToken: number;
}

const YOUTUBE_CATEGORIES = [
  { id: '20', label: 'Gaming (20)' },
  { id: '24', label: 'Entertainment (24)' },
  { id: '22', label: 'People & Blogs (22)' },
  { id: '28', label: 'Science & Tech (28)' },
  { id: '27', label: 'Education (27)' },
];

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function formatLocalDateTime(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat('es-AR', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(d);
}

function defaultScheduleInputValue(): string {
  const d = new Date(Date.now() + 2 * 60 * 60 * 1000);
  d.setMinutes(0, 0, 0);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function SocialView({ projects, refreshToken }: SocialViewProps) {
  const [status, setStatus] = useState<SocialStatusResponse | null>(null);
  const [posts, setPosts] = useState<SocialPost[]>([]);
  const [loading, setLoading] = useState(true);
  const [banner, setBanner] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  // Filters
  const [filterProject, setFilterProject] = useState('');
  const [filterPlatform, setFilterPlatform] = useState('');
  const [filterStatus, setFilterStatus] = useState('');

  // Composer state
  const [projectId, setProjectId] = useState('');
  const [accountId, setAccountId] = useState<number>(0);
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [tagsText, setTagsText] = useState('roblox, gaming, shorts');
  const [categoryId, setCategoryId] = useState('20');
  const [privacyStatus, setPrivacyStatus] =
    useState<CreateSocialPostRequest['privacy_status']>('public');
  const [madeForKids, setMadeForKids] = useState(false);
  const [publishMode, setPublishMode] =
    useState<CreateSocialPostRequest['publish_mode']>('youtube_native_schedule');
  const [tiktokScheduleInbox, setTiktokScheduleInbox] = useState(false);
  const [scheduledLocal, setScheduledLocal] = useState(defaultScheduleInputValue);

  const [mediaPath, setMediaPath] = useState('');
  const [mediaFilename, setMediaFilename] = useState('');
  const [mediaSize, setMediaSize] = useState(0);
  const [videoUploadPct, setVideoUploadPct] = useState<number | null>(null);

  const [thumbPath, setThumbPath] = useState('');
  const [thumbFilename, setThumbFilename] = useState('');
  const [thumbUploading, setThumbUploading] = useState(false);

  const [projectFiles, setProjectFiles] = useState<ProjectMarketingFile[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [connecting, setConnecting] = useState<'youtube' | 'tiktok' | null>(null);

  const loadData = useCallback(async () => {
    try {
      const [st, postsRes] = await Promise.all([
        fetchSocialStatus(),
        fetchSocialPosts(filterProject, filterPlatform, filterStatus),
      ]);
      setStatus(st);
      setPosts(postsRes.posts);
      if (st.accounts.length > 0) {
        setAccountId((curr) =>
          curr > 0 && st.accounts.some((a) => a.id === curr) ? curr : st.accounts[0].id,
        );
      }
    } catch (err) {
      setBanner({
        kind: 'err',
        text: err instanceof Error ? err.message : 'Error cargando Social / Promo',
      });
    } finally {
      setLoading(false);
    }
  }, [filterProject, filterPlatform, filterStatus]);

  useEffect(() => {
    void loadData();
  }, [loadData, refreshToken]);

  useEffect(() => {
    const onMsg = (ev: MessageEvent) => {
      const d = ev.data as { type?: string; ok?: boolean; message?: string } | null;
      if (d && d.type === 'social_oauth_complete') {
        setBanner({
          kind: d.ok ? 'ok' : 'err',
          text: d.message || (d.ok ? 'Cuenta conectada' : 'Error en OAuth'),
        });
        void loadData();
      }
    };
    window.addEventListener('message', onMsg);
    return () => window.removeEventListener('message', onMsg);
  }, [loadData]);

  const accounts = useMemo(() => status?.accounts || [], [status]);
  const selectedAccount = useMemo(
    () => accounts.find((a) => a.id === accountId) || null,
    [accounts, accountId],
  );
  const isTikTok = selectedAccount?.platform === 'tiktok';

  // Keep publishMode valid when switching between YouTube and TikTok accounts
  useEffect(() => {
    if (!selectedAccount) return;
    if (selectedAccount.platform === 'tiktok') {
      if (publishMode === 'youtube_native_schedule') {
        setPublishMode('tiktok_inbox');
      }
    } else {
      if (publishMode === 'tiktok_inbox' || publishMode === 'worker_schedule') {
        setPublishMode('youtube_native_schedule');
      }
    }
  }, [selectedAccount, publishMode]);

  useEffect(() => {
    if (!projectId) {
      setProjectFiles([]);
      return;
    }
    let cancelled = false;
    void fetchProjectMarketingMedia(projectId)
      .then((res) => {
        if (!cancelled) setProjectFiles(res.files);
      })
      .catch(() => {
        if (!cancelled) setProjectFiles([]);
      });
    const linked = accounts.find((a) => a.project_id === projectId);
    if (linked) setAccountId(linked.id);
    return () => {
      cancelled = true;
    };
  }, [projectId, accounts]);

  const projectVideos = useMemo(
    () => projectFiles.filter((f) => f.kind === 'video'),
    [projectFiles],
  );
  const projectThumbs = useMemo(
    () => projectFiles.filter((f) => f.kind === 'thumbnail'),
    [projectFiles],
  );

  const projectNameById = useMemo(() => {
    const map = new Map<string, string>();
    for (const p of projects) map.set(p.id, p.name);
    return map;
  }, [projects]);

  const handleConnect = async (platform: 'youtube' | 'tiktok') => {
    setConnecting(platform);
    setBanner(null);
    try {
      const url =
        platform === 'youtube'
          ? await getYouTubeOAuthUrl(projectId)
          : await getTikTokOAuthUrl(projectId);
      const popup = window.open(url, `${platform}_oauth`, 'width=560,height=700');
      if (!popup) {
        window.location.href = url;
      }
    } catch (err) {
      setBanner({
        kind: 'err',
        text: err instanceof Error ? err.message : `No se pudo iniciar OAuth con ${platform}`,
      });
    } finally {
      setConnecting(null);
    }
  };

  const handleCopy = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      setTimeout(() => setCopiedKey(null), 1800);
    } catch {
      // ignore
    }
  };

  const handleVideoFileSelect = async (file: File | null) => {
    if (!file) return;
    setBanner(null);
    setVideoUploadPct(0);
    try {
      const uploaded = await uploadSocialMedia('video', file, (pct) => setVideoUploadPct(pct));
      setMediaPath(uploaded.path);
      setMediaFilename(uploaded.filename);
      setMediaSize(uploaded.size_bytes);
      if (!title.trim()) {
        setTitle(uploaded.filename.replace(/\.[^.]+$/, '').replace(/[_-]+/g, ' '));
      }
    } catch (err) {
      setBanner({
        kind: 'err',
        text: err instanceof Error ? err.message : 'Error subiendo video',
      });
    } finally {
      setVideoUploadPct(null);
    }
  };

  const handleThumbFileSelect = async (file: File | null) => {
    if (!file) return;
    setBanner(null);
    setThumbUploading(true);
    try {
      const uploaded = await uploadSocialMedia('thumbnail', file);
      setThumbPath(uploaded.path);
      setThumbFilename(uploaded.filename);
    } catch (err) {
      setBanner({
        kind: 'err',
        text: err instanceof Error ? err.message : 'Error subiendo miniatura',
      });
    } finally {
      setThumbUploading(false);
    }
  };

  const needsScheduleInput =
    publishMode === 'youtube_native_schedule' ||
    publishMode === 'worker_schedule' ||
    (publishMode === 'tiktok_inbox' && tiktokScheduleInbox);

  const handleCreatePost = async (e: React.FormEvent) => {
    e.preventDefault();
    setBanner(null);

    if (!accountId || !selectedAccount) {
      setBanner({ kind: 'err', text: 'Conectá y seleccioná una cuenta primero.' });
      return;
    }
    if (!mediaPath) {
      setBanner({ kind: 'err', text: 'Subí un archivo de video o elegí uno desde el proyecto.' });
      return;
    }
    if (!title.trim()) {
      setBanner({
        kind: 'err',
        text: isTikTok ? 'Completá el caption del video.' : 'Completá el título del video.',
      });
      return;
    }

    let scheduledISO = '';
    if (needsScheduleInput) {
      const parsed = new Date(scheduledLocal);
      if (Number.isNaN(parsed.getTime())) {
        setBanner({ kind: 'err', text: 'Fecha y hora programada inválida.' });
        return;
      }
      scheduledISO = parsed.toISOString();
    }

    const tags = tagsText
      .split(',')
      .map((t) => t.trim())
      .filter(Boolean);

    setSubmitting(true);
    try {
      const created = await createSocialPost({
        project_id: projectId,
        account_id: accountId,
        title: title.trim(),
        description,
        tags,
        category_id: categoryId,
        privacy_status: publishMode === 'youtube_native_schedule' ? 'private' : privacyStatus,
        made_for_kids: madeForKids,
        publish_mode: publishMode,
        media_path: mediaPath,
        media_filename: mediaFilename,
        media_size_bytes: mediaSize,
        thumbnail_path: isTikTok ? '' : thumbPath,
        scheduled_at: scheduledISO,
      });

      const okMsg =
        created.status === 'draft'
          ? `Borrador "${created.title}" guardado.`
          : created.status === 'scheduled'
            ? `Programado "${created.title}" en el worker local para ${formatLocalDateTime(created.scheduled_at)}.`
            : `Subiendo "${created.title}" a ${created.platform === 'tiktok' ? 'TikTok' : 'YouTube'} en segundo plano...`;

      setBanner({ kind: 'ok', text: okMsg });
      setTitle('');
      setDescription('');
      setMediaPath('');
      setMediaFilename('');
      setMediaSize(0);
      setThumbPath('');
      setThumbFilename('');
      await loadData();
    } catch (err) {
      setBanner({
        kind: 'err',
        text: err instanceof Error ? err.message : 'Error creando publicación',
      });
    } finally {
      setSubmitting(false);
    }
  };

  const handlePublishOrRetry = async (postId: number) => {
    setBanner(null);
    try {
      await publishSocialPost(postId);
      setBanner({ kind: 'ok', text: `Subida iniciada para publicación #${postId}.` });
      await loadData();
    } catch (err) {
      setBanner({
        kind: 'err',
        text: err instanceof Error ? err.message : 'No se pudo iniciar la subida',
      });
    }
  };

  const handleDeletePost = async (postId: number) => {
    try {
      await deleteSocialPost(postId);
      await loadData();
    } catch (err) {
      setBanner({
        kind: 'err',
        text: err instanceof Error ? err.message : 'No se pudo eliminar',
      });
    }
  };

  const handleAssignAccountProject = async (accId: number, pid: string) => {
    try {
      await updateSocialAccountProject(accId, pid);
      await loadData();
    } catch (err) {
      setBanner({
        kind: 'err',
        text: err instanceof Error ? err.message : 'No se pudo actualizar el juego vinculado',
      });
    }
  };

  const handleDisconnectAccount = async (accId: number, name: string) => {
    if (!window.confirm(`¿Desconectar la cuenta "${name}" y borrar su historial local?`)) return;
    try {
      await deleteSocialAccount(accId);
      await loadData();
    } catch (err) {
      setBanner({
        kind: 'err',
        text: err instanceof Error ? err.message : 'No se pudo desconectar',
      });
    }
  };

  if (loading) {
    return (
      <div className="py-12 text-center text-sm text-zinc-400">
        Cargando módulo Social / Promo...
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-bold text-zinc-100">Social / Promo — YouTube &amp; TikTok</h2>
          <p className="text-xs text-zinc-400">
            YouTube (`publishAt` nativo + miniaturas) y TikTok (Inbox Upload + Direct Post + Scheduler Worker local cada 30 s). Tokens OAuth cifrados con AES-256-GCM.
          </p>
        </div>
        <button
          type="button"
          onClick={() => void loadData()}
          className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-200 hover:bg-zinc-800"
        >
          <RefreshCw className="h-3.5 w-3.5" />
          Actualizar
        </button>
      </div>

      {banner && (
        <div
          className={`rounded-xl border px-4 py-3 text-sm ${
            banner.kind === 'ok'
              ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
              : 'border-rose-500/40 bg-rose-500/10 text-rose-200'
          }`}
        >
          {banner.text}
        </div>
      )}

      {/* OAuth Setup Guides */}
      {status && (!status.youtube_configured || !status.tiktok_configured) && (
        <div className="grid gap-4 md:grid-cols-2">
          {!status.youtube_configured && (
            <div className="rounded-2xl border border-amber-500/40 bg-amber-500/10 p-4 text-xs text-amber-100">
              <div className="mb-2 flex items-center gap-2 font-semibold text-amber-200">
                <Youtube className="h-4 w-4 text-red-400" />
                Configurar OAuth de YouTube en `.env`
              </div>
              <p className="mb-2 text-amber-100/80">
                Google Cloud Console → YouTube Data API v3 → OAuth Client (Web application). Redirect URI:
              </p>
              <div className="mb-2 flex flex-wrap items-center gap-2">
                <code className="rounded bg-zinc-950/80 px-2 py-1 font-mono text-[11px]">
                  {status.youtube_redirect_uri}
                </code>
                <button
                  type="button"
                  onClick={() => void handleCopy('yt', status.youtube_redirect_uri)}
                  className="inline-flex items-center gap-1 rounded border border-amber-400/40 bg-amber-500/20 px-2 py-0.5 text-[11px]"
                >
                  <Copy className="h-3 w-3" />
                  {copiedKey === 'yt' ? 'Copiado' : 'Copiar'}
                </button>
              </div>
              <pre className="overflow-x-auto rounded-lg bg-zinc-950/80 p-2 font-mono text-[11px] text-zinc-200">
{`YOUTUBE_CLIENT_ID=...
YOUTUBE_CLIENT_SECRET=...`}
              </pre>
            </div>
          )}

          {!status.tiktok_configured && (
            <div className="rounded-2xl border border-cyan-500/30 bg-cyan-500/10 p-4 text-xs text-cyan-100">
              <div className="mb-2 flex items-center gap-2 font-semibold text-cyan-200">
                <Music2 className="h-4 w-4 text-cyan-400" />
                Configurar OAuth de TikTok en `.env`
              </div>
              <p className="mb-2 text-cyan-100/80">
                TikTok for Developers → Login Kit + Content Posting API (`video.upload`, `video.publish`). Redirect URI:
              </p>
              <div className="mb-2 flex flex-wrap items-center gap-2">
                <code className="rounded bg-zinc-950/80 px-2 py-1 font-mono text-[11px]">
                  {status.tiktok_redirect_uri}
                </code>
                <button
                  type="button"
                  onClick={() => void handleCopy('tt', status.tiktok_redirect_uri)}
                  className="inline-flex items-center gap-1 rounded border border-cyan-400/40 bg-cyan-500/20 px-2 py-0.5 text-[11px]"
                >
                  <Copy className="h-3 w-3" />
                  {copiedKey === 'tt' ? 'Copiado' : 'Copiar'}
                </button>
              </div>
              <pre className="overflow-x-auto rounded-lg bg-zinc-950/80 p-2 font-mono text-[11px] text-zinc-200">
{`TIKTOK_CLIENT_KEY=...
TIKTOK_CLIENT_SECRET=...`}
              </pre>
            </div>
          )}
        </div>
      )}

      {/* Connected Accounts Section */}
      <section className="rounded-2xl border border-zinc-800 bg-zinc-900/60 p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold text-zinc-100">Cuentas Conectadas</h3>
            <p className="text-xs text-zinc-400">
              Conectá varios canales de YouTube y cuentas de TikTok; podés asignar cada cuenta a un juego por defecto.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => void handleConnect('youtube')}
              disabled={connecting !== null || !status?.youtube_configured}
              className="inline-flex items-center gap-1.5 rounded-lg bg-red-600 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-red-500 disabled:cursor-not-allowed disabled:opacity-40"
            >
              <Youtube className="h-4 w-4" />
              {connecting === 'youtube' ? 'Abriendo Google...' : 'Conectar YouTube'}
            </button>
            <button
              type="button"
              onClick={() => void handleConnect('tiktok')}
              disabled={connecting !== null || !status?.tiktok_configured}
              className="inline-flex items-center gap-1.5 rounded-lg bg-cyan-600 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-cyan-500 disabled:cursor-not-allowed disabled:opacity-40"
            >
              <Music2 className="h-4 w-4" />
              {connecting === 'tiktok' ? 'Abriendo TikTok...' : 'Conectar TikTok'}
            </button>
          </div>
        </div>

        {accounts.length === 0 ? (
          <div className="rounded-xl border border-dashed border-zinc-800 bg-zinc-950/50 p-6 text-center text-xs text-zinc-400">
            Todavía no hay cuentas conectadas. Configurá tus credenciales en `.env` y conectá YouTube o TikTok arriba.
          </div>
        ) : (
          <div className="grid gap-3 md:grid-cols-2">
            {accounts.map((acc) => {
              const tt = acc.platform === 'tiktok';
              return (
                <div
                  key={acc.id}
                  className="flex items-center justify-between gap-3 rounded-xl border border-zinc-800 bg-zinc-950/80 p-3.5"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    {acc.avatar_url ? (
                      <img
                        src={acc.avatar_url}
                        alt={acc.display_name}
                        className="h-10 w-10 rounded-full border border-zinc-700 object-cover"
                      />
                    ) : (
                      <div
                        className={`flex h-10 w-10 items-center justify-center rounded-full ${
                          tt ? 'bg-cyan-600/20 text-cyan-400' : 'bg-red-600/20 text-red-400'
                        }`}
                      >
                        {tt ? <Music2 className="h-5 w-5" /> : <Youtube className="h-5 w-5" />}
                      </div>
                    )}
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="truncate text-sm font-semibold text-zinc-100">
                          {acc.display_name}
                        </span>
                        <span
                          className={`rounded px-1.5 py-0.5 text-[10px] font-semibold ${
                            tt
                              ? 'bg-cyan-500/15 text-cyan-300'
                              : 'bg-red-500/15 text-red-300'
                          }`}
                        >
                          {tt ? 'TikTok' : 'YouTube'}
                        </span>
                        <span
                          className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                            acc.status === 'connected'
                              ? 'bg-emerald-500/15 text-emerald-300'
                              : 'bg-amber-500/15 text-amber-300'
                          }`}
                        >
                          {acc.status === 'connected' ? 'Conectado' : acc.status}
                        </span>
                      </div>
                      <p className="truncate font-mono text-[11px] text-zinc-500">
                        {acc.handle || acc.external_id}
                      </p>
                    </div>
                  </div>

                  <div className="flex items-center gap-2">
                    <select
                      value={acc.project_id}
                      onChange={(e) => void handleAssignAccountProject(acc.id, e.target.value)}
                      className="rounded-lg border border-zinc-800 bg-zinc-900 px-2 py-1 text-xs text-zinc-200"
                      title="Juego asociado por defecto"
                    >
                      <option value="">Todos los juegos</option>
                      {projects.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.name}
                        </option>
                      ))}
                    </select>
                    <button
                      type="button"
                      onClick={() => void handleDisconnectAccount(acc.id, acc.display_name)}
                      className="rounded-lg border border-zinc-800 p-1.5 text-zinc-400 hover:border-rose-500/40 hover:text-rose-300"
                      title="Desconectar cuenta"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* Main Split: Composer + Scheduled/Published Queue */}
      <div className="grid gap-6 lg:grid-cols-12">
        {/* Composer */}
        <form
          onSubmit={handleCreatePost}
          className="space-y-4 rounded-2xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-5"
        >
          <div className="flex items-center gap-2">
            <Film className="h-4 w-4 text-indigo-400" />
            <h3 className="text-sm font-semibold text-zinc-100">
              {isTikTok ? 'Subir / Programar Video en TikTok' : 'Subir / Programar Video en YouTube'}
            </h3>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-zinc-400">Juego</label>
              <select
                value={projectId}
                onChange={(e) => setProjectId(e.target.value)}
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-zinc-100"
              >
                <option value="">General / Sin juego específico</option>
                {projects.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label className="mb-1 block text-xs font-medium text-zinc-400">Cuenta destino</label>
              <select
                value={accountId}
                onChange={(e) => setAccountId(Number(e.target.value))}
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-zinc-100"
                required
              >
                {accounts.length === 0 && <option value={0}>Sin cuentas conectadas</option>}
                {accounts.map((a) => (
                  <option key={a.id} value={a.id}>
                    [{a.platform === 'tiktok' ? 'TikTok' : 'YT'}] {a.display_name}
                  </option>
                ))}
              </select>
            </div>
          </div>

          {/* Video picker */}
          <div className="space-y-2 rounded-xl border border-zinc-800 bg-zinc-950/60 p-3.5">
            <div className="flex items-center justify-between">
              <span className="text-xs font-medium text-zinc-300">Archivo de video (.mp4, .mov, .webm)</span>
              <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg bg-indigo-600 px-2.5 py-1 text-xs font-medium text-white hover:bg-indigo-500">
                <Upload className="h-3.5 w-3.5" />
                Elegir archivo
                <input
                  type="file"
                  accept=".mp4,.mov,.webm,.mkv,.m4v,video/*"
                  className="hidden"
                  onChange={(e) => void handleVideoFileSelect(e.target.files?.[0] || null)}
                />
              </label>
            </div>

            {videoUploadPct !== null && (
              <div className="space-y-1">
                <div className="h-1.5 w-full overflow-hidden rounded-full bg-zinc-800">
                  <div
                    className="h-full bg-indigo-500 transition-all"
                    style={{ width: `${videoUploadPct}%` }}
                  />
                </div>
                <p className="text-[11px] text-zinc-400">Copiando al servidor local... {videoUploadPct}%</p>
              </div>
            )}

            {mediaFilename ? (
              <div className="flex items-center justify-between rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-200">
                <span className="truncate font-mono">{mediaFilename}</span>
                <span className="ml-2 shrink-0 text-[11px] text-emerald-300">
                  {formatBytes(mediaSize)}
                </span>
              </div>
            ) : (
              <p className="text-[11px] text-zinc-500">Ningún video seleccionado todavía.</p>
            )}

            {projectVideos.length > 0 && (
              <div className="pt-1">
                <p className="mb-1 flex items-center gap-1 text-[11px] text-zinc-400">
                  <FolderOpen className="h-3 w-3" />
                  O elegí desde `assets/exports/marketing/` del juego:
                </p>
                <div className="flex flex-wrap gap-1.5">
                  {projectVideos.map((f) => (
                    <button
                      key={f.path}
                      type="button"
                      onClick={() => {
                        setMediaPath(f.path);
                        setMediaFilename(f.filename);
                        setMediaSize(f.size_bytes);
                        if (!title.trim()) {
                          setTitle(f.filename.replace(/\.[^.]+$/, '').replace(/[_-]+/g, ' '));
                        }
                      }}
                      className="rounded-md border border-zinc-700 bg-zinc-900 px-2 py-1 font-mono text-[11px] text-zinc-300 hover:border-indigo-500"
                    >
                      {f.filename} ({formatBytes(f.size_bytes)})
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>

          {/* Optional custom thumbnail (YouTube only) */}
          {!isTikTok && (
            <div className="space-y-2 rounded-xl border border-zinc-800 bg-zinc-950/60 p-3">
              <div className="flex items-center justify-between">
                <span className="flex items-center gap-1.5 text-xs font-medium text-zinc-300">
                  <ImageIcon className="h-3.5 w-3.5 text-zinc-400" />
                  Miniatura personalizada (opcional)
                </span>
                <label className="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-zinc-700 bg-zinc-900 px-2.5 py-1 text-[11px] font-medium text-zinc-200 hover:bg-zinc-800">
                  {thumbUploading ? 'Subiendo...' : 'Subir PNG/JPG'}
                  <input
                    type="file"
                    accept=".png,.jpg,.jpeg,.webp,image/*"
                    className="hidden"
                    onChange={(e) => void handleThumbFileSelect(e.target.files?.[0] || null)}
                  />
                </label>
              </div>
              {thumbFilename && (
                <div className="flex items-center justify-between rounded-md bg-zinc-900 px-2.5 py-1.5 text-[11px] text-zinc-200">
                  <span className="truncate font-mono">{thumbFilename}</span>
                  <button
                    type="button"
                    onClick={() => {
                      setThumbPath('');
                      setThumbFilename('');
                    }}
                    className="text-zinc-500 hover:text-rose-300"
                  >
                    Quitar
                  </button>
                </div>
              )}
              {projectThumbs.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {projectThumbs.map((f) => (
                    <button
                      key={f.path}
                      type="button"
                      onClick={() => {
                        setThumbPath(f.path);
                        setThumbFilename(f.filename);
                      }}
                      className="rounded border border-zinc-800 bg-zinc-900 px-2 py-0.5 font-mono text-[10px] text-zinc-400 hover:border-indigo-500 hover:text-zinc-200"
                    >
                      {f.filename}
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}

          {/* Metadata */}
          <div>
            <div className="mb-1 flex items-center justify-between">
              <label className="text-xs font-medium text-zinc-400">
                {isTikTok ? 'Título / Caption principal' : 'Título'}
              </label>
              <span className="font-mono text-[10px] text-zinc-500">
                {title.length}/{isTikTok ? 2200 : 100}
              </span>
            </div>
            <input
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              maxLength={isTikTok ? 2200 : 100}
              placeholder={
                isTikTok
                  ? 'Ej: ¡Nuevo mapa secreto en EcoForge! ¿Llegás al final?'
                  : 'Ej: ¡Nuevo mapa secreto en EcoForge! #roblox #shorts'
              }
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-zinc-100 placeholder:text-zinc-600"
              required
            />
          </div>

          <div>
            <label className="mb-1 block text-xs font-medium text-zinc-400">
              {isTikTok ? 'Texto extra del caption (opcional)' : 'Descripción'}
            </label>
            <textarea
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              rows={isTikTok ? 3 : 4}
              maxLength={5000}
              placeholder="Link al juego en Roblox, novedades de la actualización..."
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-zinc-100 placeholder:text-zinc-600"
            />
          </div>

          <div className={`grid gap-3 ${isTikTok ? 'grid-cols-1' : 'sm:grid-cols-2'}`}>
            <div>
              <label className="mb-1 block text-xs font-medium text-zinc-400">
                {isTikTok ? 'Hashtags (separados por coma)' : 'Tags (separados por coma)'}
              </label>
              <input
                type="text"
                value={tagsText}
                onChange={(e) => setTagsText(e.target.value)}
                placeholder="roblox, tycoon, gaming"
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-zinc-100"
              />
            </div>

            {!isTikTok && (
              <div>
                <label className="mb-1 block text-xs font-medium text-zinc-400">Categoría</label>
                <select
                  value={categoryId}
                  onChange={(e) => setCategoryId(e.target.value)}
                  className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-zinc-100"
                >
                  {YOUTUBE_CATEGORIES.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.label}
                    </option>
                  ))}
                </select>
              </div>
            )}
          </div>

          {!isTikTok && (
            <label className="flex items-center gap-2 text-xs text-zinc-300">
              <input
                type="checkbox"
                checked={madeForKids}
                onChange={(e) => setMadeForKids(e.target.checked)}
                className="rounded border-zinc-700 bg-zinc-950"
              />
              Contenido creado para niños (`selfDeclaredMadeForKids`)
            </label>
          )}

          {/* Publish mode */}
          <div className="space-y-2.5 rounded-xl border border-zinc-800 bg-zinc-950/60 p-3.5">
            <label className="block text-xs font-medium text-zinc-300">Modo de publicación</label>

            {isTikTok ? (
              <>
                <div className="grid grid-cols-2 gap-1.5">
                  <button
                    type="button"
                    onClick={() => setPublishMode('tiktok_inbox')}
                    className={`rounded-lg border px-2 py-1.5 text-[11px] font-medium transition ${
                      publishMode === 'tiktok_inbox'
                        ? 'border-cyan-500 bg-cyan-600/20 text-cyan-200'
                        : 'border-zinc-800 bg-zinc-900 text-zinc-400 hover:text-zinc-200'
                    }`}
                  >
                    Inbox (Borrador App)
                  </button>
                  <button
                    type="button"
                    onClick={() => setPublishMode('worker_schedule')}
                    className={`rounded-lg border px-2 py-1.5 text-[11px] font-medium transition ${
                      publishMode === 'worker_schedule'
                        ? 'border-cyan-500 bg-cyan-600/20 text-cyan-200'
                        : 'border-zinc-800 bg-zinc-900 text-zinc-400 hover:text-zinc-200'
                    }`}
                  >
                    Programar Direct Post
                  </button>
                  <button
                    type="button"
                    onClick={() => setPublishMode('publish_now')}
                    className={`rounded-lg border px-2 py-1.5 text-[11px] font-medium transition ${
                      publishMode === 'publish_now'
                        ? 'border-cyan-500 bg-cyan-600/20 text-cyan-200'
                        : 'border-zinc-800 bg-zinc-900 text-zinc-400 hover:text-zinc-200'
                    }`}
                  >
                    Direct Post Ahora
                  </button>
                  <button
                    type="button"
                    onClick={() => setPublishMode('draft')}
                    className={`rounded-lg border px-2 py-1.5 text-[11px] font-medium transition ${
                      publishMode === 'draft'
                        ? 'border-indigo-500 bg-indigo-600/20 text-indigo-200'
                        : 'border-zinc-800 bg-zinc-900 text-zinc-400 hover:text-zinc-200'
                    }`}
                  >
                    Borrador Local
                  </button>
                </div>

                {publishMode === 'tiktok_inbox' && (
                  <label className="flex items-center gap-2 pt-1 text-[11px] text-zinc-300">
                    <input
                      type="checkbox"
                      checked={tiktokScheduleInbox}
                      onChange={(e) => setTiktokScheduleInbox(e.target.checked)}
                      className="rounded border-zinc-700 bg-zinc-950"
                    />
                    Programar envío al Inbox con el worker local
                  </label>
                )}

                {needsScheduleInput && (
                  <div className="space-y-1.5 pt-1">
                    <label className="block text-[11px] text-zinc-400">
                      Fecha y hora de publicación (worker local)
                    </label>
                    <input
                      type="datetime-local"
                      value={scheduledLocal}
                      onChange={(e) => setScheduledLocal(e.target.value)}
                      className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-zinc-100"
                      required
                    />
                    <p className="text-[11px] text-zinc-500">
                      TikTok no tiene programación nativa en API: Control Tower ejecuta la subida automáticamente a esa hora (dejá `./start.sh` o el servicio macOS activo).
                    </p>
                  </div>
                )}

                {publishMode !== 'tiktok_inbox' && (
                  <div className="pt-1">
                    <label className="mb-1 block text-[11px] text-zinc-400">Visibilidad TikTok</label>
                    <select
                      value={privacyStatus}
                      onChange={(e) =>
                        setPrivacyStatus(
                          e.target.value as CreateSocialPostRequest['privacy_status'],
                        )
                      }
                      className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-zinc-100"
                    >
                      <option value="public">Público (PUBLIC_TO_EVERYONE)</option>
                      <option value="friends">Amigos (MUTUAL_FOLLOW_FRIENDS)</option>
                      <option value="followers">Seguidores (FOLLOWER_OF_CREATOR)</option>
                      <option value="private">Solo yo (SELF_ONLY)</option>
                    </select>
                    <p className="mt-1 text-[11px] text-zinc-500">
                      Si tu app TikTok aún no pasó auditoría, TikTok ajusta Direct Post a `SELF_ONLY` automáticamente (o usá modo Inbox).
                    </p>
                  </div>
                )}
              </>
            ) : (
              <>
                <div className="grid grid-cols-3 gap-1.5">
                  <button
                    type="button"
                    onClick={() => setPublishMode('youtube_native_schedule')}
                    className={`rounded-lg border px-2 py-1.5 text-[11px] font-medium transition ${
                      publishMode === 'youtube_native_schedule'
                        ? 'border-indigo-500 bg-indigo-600/20 text-indigo-200'
                        : 'border-zinc-800 bg-zinc-900 text-zinc-400 hover:text-zinc-200'
                    }`}
                  >
                    Programar
                  </button>
                  <button
                    type="button"
                    onClick={() => setPublishMode('publish_now')}
                    className={`rounded-lg border px-2 py-1.5 text-[11px] font-medium transition ${
                      publishMode === 'publish_now'
                        ? 'border-indigo-500 bg-indigo-600/20 text-indigo-200'
                        : 'border-zinc-800 bg-zinc-900 text-zinc-400 hover:text-zinc-200'
                    }`}
                  >
                    Subir ahora
                  </button>
                  <button
                    type="button"
                    onClick={() => setPublishMode('draft')}
                    className={`rounded-lg border px-2 py-1.5 text-[11px] font-medium transition ${
                      publishMode === 'draft'
                        ? 'border-indigo-500 bg-indigo-600/20 text-indigo-200'
                        : 'border-zinc-800 bg-zinc-900 text-zinc-400 hover:text-zinc-200'
                    }`}
                  >
                    Borrador
                  </button>
                </div>

                {publishMode === 'youtube_native_schedule' ? (
                  <div className="space-y-1.5 pt-1">
                    <label className="block text-[11px] text-zinc-400">
                      Fecha y hora de estreno (horario local)
                    </label>
                    <input
                      type="datetime-local"
                      value={scheduledLocal}
                      onChange={(e) => setScheduledLocal(e.target.value)}
                      className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-zinc-100"
                      required
                    />
                    <p className="text-[11px] text-zinc-500">
                      Se sube ahora como <strong>privado</strong> con `publishAt` nativo: YouTube lo hace público automáticamente aunque tu Mac esté apagada.
                    </p>
                  </div>
                ) : (
                  <div className="pt-1">
                    <label className="mb-1 block text-[11px] text-zinc-400">Visibilidad</label>
                    <select
                      value={privacyStatus}
                      onChange={(e) =>
                        setPrivacyStatus(
                          e.target.value as CreateSocialPostRequest['privacy_status'],
                        )
                      }
                      className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-zinc-100"
                    >
                      <option value="public">Público</option>
                      <option value="unlisted">Oculto (Unlisted)</option>
                      <option value="private">Privado</option>
                    </select>
                  </div>
                )}
              </>
            )}
          </div>

          <button
            type="submit"
            disabled={submitting || videoUploadPct !== null || accounts.length === 0}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-indigo-600 px-4 py-2.5 text-xs font-semibold text-white transition hover:bg-indigo-500 disabled:cursor-not-allowed disabled:opacity-40"
          >
            {submitting ? (
              <Loader2 className="h-4 w-4 animate-spin" />
            ) : publishMode === 'tiktok_inbox' ? (
              <Inbox className="h-4 w-4" />
            ) : needsScheduleInput ? (
              <CalendarClock className="h-4 w-4" />
            ) : (
              <Send className="h-4 w-4" />
            )}
            {publishMode === 'draft'
              ? 'Guardar borrador'
              : publishMode === 'tiktok_inbox'
                ? tiktokScheduleInbox
                  ? 'Programar envío al Inbox de TikTok'
                  : 'Enviar al Inbox de TikTok'
                : publishMode === 'worker_schedule'
                  ? 'Programar Direct Post en TikTok'
                  : publishMode === 'youtube_native_schedule'
                    ? 'Subir y programar en YouTube'
                    : isTikTok
                      ? 'Publicar ahora en TikTok'
                      : 'Subir ahora a YouTube'}
          </button>
        </form>

        {/* Queue / History */}
        <section className="space-y-4 rounded-2xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-7">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-sm font-semibold text-zinc-100">
              Calendario y Cola de Publicaciones ({posts.length})
            </h3>
            <div className="flex flex-wrap items-center gap-2">
              <select
                value={filterPlatform}
                onChange={(e) => setFilterPlatform(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1 text-xs text-zinc-200"
              >
                <option value="">Todas las redes</option>
                <option value="youtube">YouTube</option>
                <option value="tiktok">TikTok</option>
              </select>
              <select
                value={filterProject}
                onChange={(e) => setFilterProject(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1 text-xs text-zinc-200"
              >
                <option value="">Todos los juegos</option>
                {projects.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
              <select
                value={filterStatus}
                onChange={(e) => setFilterStatus(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1 text-xs text-zinc-200"
              >
                <option value="">Todos los estados</option>
                <option value="scheduled">Programados</option>
                <option value="uploading">Subiendo</option>
                <option value="published">Publicados</option>
                <option value="draft">Borradores</option>
                <option value="failed">Con error</option>
              </select>
            </div>
          </div>

          {posts.length === 0 ? (
            <div className="rounded-xl border border-dashed border-zinc-800 bg-zinc-950/50 py-14 text-center text-xs text-zinc-500">
              Aún no hay publicaciones registradas con estos filtros.
            </div>
          ) : (
            <div className="space-y-3">
              {posts.map((post) => {
                const tt = post.platform === 'tiktok';
                return (
                  <div
                    key={post.id}
                    className="rounded-xl border border-zinc-800 bg-zinc-950/80 p-4 transition hover:border-zinc-700"
                  >
                    <div className="flex flex-wrap items-start justify-between gap-2">
                      <div className="min-w-0 flex-1 space-y-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <StatusPill status={post.status} />
                          <span
                            className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-semibold ${
                              tt
                                ? 'bg-cyan-500/15 text-cyan-300'
                                : 'bg-red-500/15 text-red-300'
                            }`}
                          >
                            {tt ? <Music2 className="h-3 w-3" /> : <Youtube className="h-3 w-3" />}
                            {post.account_name || `Cuenta #${post.account_id}`}
                          </span>
                          <ModeBadge mode={post.publish_mode} />
                          {post.project_id && (
                            <span className="rounded bg-indigo-500/15 px-1.5 py-0.5 text-[10px] font-medium text-indigo-300">
                              {projectNameById.get(post.project_id) || post.project_id}
                            </span>
                          )}
                        </div>

                        <h4 className="text-sm font-semibold text-zinc-100">{post.title}</h4>
                        {post.description && (
                          <p className="line-clamp-2 text-xs text-zinc-400">{post.description}</p>
                        )}

                        <div className="flex flex-wrap items-center gap-3 pt-1 text-[11px] text-zinc-500">
                          <span className="font-mono">
                            {post.media_filename} ({formatBytes(post.media_size_bytes)})
                          </span>
                          {post.scheduled_at && (
                            <span className="inline-flex items-center gap-1 text-sky-300">
                              <Clock className="h-3 w-3" />
                              Programado: {formatLocalDateTime(post.scheduled_at)}
                            </span>
                          )}
                          {post.published_at && (
                            <span className="inline-flex items-center gap-1 text-emerald-300">
                              <CheckCircle2 className="h-3 w-3" />
                              Enviado: {formatLocalDateTime(post.published_at)}
                            </span>
                          )}
                        </div>
                      </div>

                      <div className="flex items-center gap-1.5">
                        {post.remote_url && (
                          <a
                            href={post.remote_url}
                            target="_blank"
                            rel="noreferrer"
                            className="inline-flex items-center gap-1 rounded-lg border border-zinc-700 bg-zinc-900 px-2.5 py-1 text-[11px] font-medium text-zinc-200 hover:border-indigo-500"
                          >
                            <ExternalLink className="h-3 w-3" />
                            Ver
                          </a>
                        )}
                        {!tt && post.remote_video_id && (
                          <a
                            href={`https://studio.youtube.com/video/${post.remote_video_id}/edit`}
                            target="_blank"
                            rel="noreferrer"
                            className="inline-flex items-center gap-1 rounded-lg border border-zinc-800 bg-zinc-900 px-2 py-1 text-[11px] text-zinc-400 hover:text-zinc-200"
                          >
                            Studio
                          </a>
                        )}
                        {(post.status === 'draft' || post.status === 'failed') && (
                          <button
                            type="button"
                            onClick={() => void handlePublishOrRetry(post.id)}
                            className="inline-flex items-center gap-1 rounded-lg bg-indigo-600 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-indigo-500"
                          >
                            <Upload className="h-3 w-3" />
                            {post.status === 'failed' ? 'Reintentar' : 'Subir'}
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => void handleDeletePost(post.id)}
                          className="rounded-lg border border-zinc-800 p-1.5 text-zinc-500 hover:border-rose-500/40 hover:text-rose-300"
                          title="Eliminar registro"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>

                    {post.error_message && (
                      <div
                        className={`mt-2.5 rounded-lg border px-3 py-2 font-mono text-[11px] ${
                          post.status === 'failed'
                            ? 'border-rose-500/30 bg-rose-500/10 text-rose-200'
                            : 'border-amber-500/30 bg-amber-500/10 text-amber-200'
                        }`}
                      >
                        {post.error_message}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}

function ModeBadge({ mode }: { mode: string }) {
  switch (mode) {
    case 'youtube_native_schedule':
      return (
        <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300">
          YouTube nativo
        </span>
      );
    case 'worker_schedule':
      return (
        <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300">
          Worker local
        </span>
      );
    case 'tiktok_inbox':
      return (
        <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300">
          Inbox TikTok
        </span>
      );
    default:
      return null;
  }
}

function StatusPill({ status }: { status: string }) {
  switch (status) {
    case 'scheduled':
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-semibold text-sky-300">
          <CalendarClock className="h-3 w-3" />
          Programado
        </span>
      );
    case 'uploading':
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold text-amber-300">
          <Loader2 className="h-3 w-3 animate-spin" />
          Subiendo...
        </span>
      );
    case 'published':
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
          <CheckCircle2 className="h-3 w-3" />
          Publicado
        </span>
      );
    case 'failed':
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-rose-500/15 px-2 py-0.5 text-[10px] font-semibold text-rose-300">
          <AlertTriangle className="h-3 w-3" />
          Error
        </span>
      );
    default:
      return (
        <span className="rounded-full bg-zinc-800 px-2 py-0.5 text-[10px] font-semibold text-zinc-300">
          Borrador
        </span>
      );
  }
}
