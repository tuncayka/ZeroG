const i18n = window.ZeroGi18n || {
  t: (key) => key,
  getLang: () => 'en',
  setLang: () => 'en',
  getLocale: () => 'en-US',
  applyDomTranslations: () => {},
};
const t = (key, vars) => i18n.t(key, vars);
const getLang = () => i18n.getLang();
const setLang = (lang) => i18n.setLang(lang);
const getLocale = () => i18n.getLocale();

const STORAGE_KEYS = {
  model: 'agy_mobile_model',
  workspace: 'agy_mobile_workspace',
  mode: 'agy_mobile_mode',
  effort: 'agy_mobile_effort',
  collapsedProjects: 'agy_mobile_project_collapse',
  rightPanelTab: 'agy_mobile_panel_tab',
  terminalHistory: 'agy_mobile_term_history',
};

const SESSION_KEYS = {
  activeJob: 'agy_mobile_active_job',
};

const JOB_POLL_INTERVAL_MS = 750;
const EFFORT_SUFFIX_RE = /-(low|medium|high|xhigh|max)$/i;

const VALID_MODES = new Set(['', 'plan', 'accept-edits']);
const VALID_EFFORTS = new Set(['low', 'medium', 'high', 'xhigh', 'max']);
const VALID_PANEL_TABS = new Set(['files', 'media', 'git', 'terminal']);
const DEFAULT_TERMINAL_CHIPS = ['git status', 'ls -la', 'git log -n 5 --oneline', 'pwd'];

const SLASH_COMMANDS = [
  { cmd: '/plan', descKey: 'slash.plan' },
  { cmd: '/swarm', descKey: 'slash.swarm' },
  { cmd: '/grill-me', descKey: 'slash.grillMe' },
  { cmd: '/compact', descKey: 'slash.compact' },
  { cmd: '/goal', descKey: 'slash.goal' },
  { cmd: '/boost', descKey: 'slash.boost' },
  { cmd: '/learn', descKey: 'slash.learn' },
];

function loadSavedMode() {
  const saved = localStorage.getItem(STORAGE_KEYS.mode) || '';
  return VALID_MODES.has(saved) ? saved : '';
}

function loadSavedEffort() {
  const saved = (localStorage.getItem(STORAGE_KEYS.effort) || '').toLowerCase();
  return VALID_EFFORTS.has(saved) ? saved : '';
}

function saveActiveJobSession(jobId, conversationId = '') {
  if (!jobId) return;
  try {
    sessionStorage.setItem(
      SESSION_KEYS.activeJob,
      JSON.stringify({
        jobId,
        conversationId: conversationId || '',
        savedAt: Date.now(),
      })
    );
  } catch {
    // ignore storage errors
  }
}

function loadActiveJobSession() {
  try {
    const raw = sessionStorage.getItem(SESSION_KEYS.activeJob);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed.jobId !== 'string' || !parsed.jobId) return null;
    // Ignore stale entries older than 35 minutes
    if (typeof parsed.savedAt === 'number' && Date.now() - parsed.savedAt > 35 * 60 * 1000) {
      sessionStorage.removeItem(SESSION_KEYS.activeJob);
      return null;
    }
    return {
      jobId: parsed.jobId,
      conversationId: typeof parsed.conversationId === 'string' ? parsed.conversationId : '',
    };
  } catch {
    return null;
  }
}

function clearActiveJobSession(expectedJobId = '') {
  try {
    if (expectedJobId) {
      const current = loadActiveJobSession();
      if (current && current.jobId !== expectedJobId) return;
    }
    sessionStorage.removeItem(SESSION_KEYS.activeJob);
  } catch {
    // ignore storage errors
  }
}

const MESSAGE_PAGE_SIZE = 80;

function loadCollapsedProjects() {
  try {
    const raw = localStorage.getItem(STORAGE_KEYS.collapsedProjects);
    if (!raw) return {};
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {};
  } catch {
    return {};
  }
}

function saveCollapsedProjects(map) {
  try {
    localStorage.setItem(STORAGE_KEYS.collapsedProjects, JSON.stringify(map));
  } catch {
    // ignore storage quota errors
  }
}

function loadSavedPanelTab() {
  const saved = localStorage.getItem(STORAGE_KEYS.rightPanelTab) || 'files';
  return VALID_PANEL_TABS.has(saved) ? saved : 'files';
}

function loadTerminalHistory() {
  try {
    const raw = localStorage.getItem(STORAGE_KEYS.terminalHistory);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((c) => typeof c === 'string' && c.trim()).slice(0, 20) : [];
  } catch {
    return [];
  }
}

function saveTerminalHistory(list) {
  try {
    localStorage.setItem(STORAGE_KEYS.terminalHistory, JSON.stringify(list.slice(0, 20)));
  } catch {
    // ignore storage quota errors
  }
}

const state = {
  conversations: [],
  conversationsLoaded: false,
  activeConversationId: null,
  activeConversation: null,
  lastRenderedConvSig: '',
  backgroundScrollAnchor: null,
  mediaPinCleanup: null,
  hasMoreMessages: false,
  oldestStepIndex: -1,
  totalMessages: 0,
  isLoadingOlder: false,
  models: [],
  modelsLoaded: false,
  defaultModel: '',
  defaultEffort: '',
  workspaces: [],
  workspacesLoaded: false,
  selectedModel: localStorage.getItem(STORAGE_KEYS.model) || '',
  selectedWorkspace: localStorage.getItem(STORAGE_KEYS.workspace) || '',
  selectedMode: loadSavedMode(),
  selectedEffort: loadSavedEffort(),
  collapsedProjects: loadCollapsedProjects(),
  searchQuery: '',
  pendingAttachments: [],
  messageQueue: [],
  queueDispatchingNow: false,
  slashMenuOpen: false,
  modelPickerOpen: false,
  isStreaming: false,
  isCreatingProject: false,
  activeJobId: null,
  activeJobConversationId: null,
  activeJobPollTimer: null,
  activeJobPollToken: 0,
  activeJobConsecutiveErrors: 0,
  activeJobAssistantEl: null,
  activeJobSnapshotSig: '',
  activeJobPollNow: null,
  drawerOpen: false,
  rightPanelOpen: false,
  rightPanelTab: loadSavedPanelTab(),
  artifactsCount: 0,
  gitChangedCount: 0,
  gitStatus: null,
  gitDiffCache: new Map(),
  filesWorkspace: '',
  filesPath: '',
  filesEntries: [],
  filesLoading: false,
  filesError: '',
  projectMediaWorkspace: '',
  projectMediaItems: [],
  projectMediaLoading: false,
  projectMediaError: '',
  terminalRunning: false,
  terminalRunId: '',
  terminalAbortController: null,
  terminalHistory: loadTerminalHistory(),
  terminalHistoryIndex: -1,
  terminalHasOutput: false,
  docModalRawContent: '',
  watchEventSource: null,
  watchConversationId: null,
  watchConnected: false,
  watchRefreshInFlight: false,
  watchRefreshQueued: false,
  swRegistration: null,
  pushSupported: false,
  pushSubscribed: false,
  pushBusy: false,
  settingsOpen: false,
};

const el = {
  app: document.getElementById('app'),
  drawer: document.getElementById('drawer'),
  drawerBackdrop: document.getElementById('drawerBackdrop'),
  drawerToggleBtn: document.getElementById('drawerToggleBtn'),
  drawerCloseBtn: document.getElementById('drawerCloseBtn'),
  newChatBtn: document.getElementById('newChatBtn'),
  newProjectBtn: document.getElementById('newProjectBtn'),
  searchInput: document.getElementById('searchInput'),
  searchClearBtn: document.getElementById('searchClearBtn'),
  conversationList: document.getElementById('conversationList'),
  refreshListBtn: document.getElementById('refreshListBtn'),
  healthStatus: document.getElementById('healthStatus'),

  newProjectModal: document.getElementById('newProjectModal'),
  newProjectCloseBtn: document.getElementById('newProjectCloseBtn'),
  newProjectForm: document.getElementById('newProjectForm'),
  newProjectNameInput: document.getElementById('newProjectNameInput'),
  newProjectPathPreview: document.getElementById('newProjectPathPreview'),
  newProjectError: document.getElementById('newProjectError'),
  newProjectCancelBtn: document.getElementById('newProjectCancelBtn'),
  newProjectSubmitBtn: document.getElementById('newProjectSubmitBtn'),

  chatTitle: document.getElementById('chatTitle'),
  renameChatBtn: document.getElementById('renameChatBtn'),
  renameChatModal: document.getElementById('renameChatModal'),
  renameChatCloseBtn: document.getElementById('renameChatCloseBtn'),
  renameChatForm: document.getElementById('renameChatForm'),
  renameChatInput: document.getElementById('renameChatInput'),
  renameChatError: document.getElementById('renameChatError'),
  renameChatCancelBtn: document.getElementById('renameChatCancelBtn'),
  renameChatSubmitBtn: document.getElementById('renameChatSubmitBtn'),
  chatWorkspaceBadge: document.getElementById('chatWorkspaceBadge'),
  liveIndicator: document.getElementById('liveIndicator'),
  desktopHandoffBtn: document.getElementById('desktopHandoffBtn'),
  rightPanelBtn: document.getElementById('rightPanelBtn'),
  rightPanelBadge: document.getElementById('rightPanelBadge'),
  settingsBtn: document.getElementById('settingsBtn'),
  settingsPopover: document.getElementById('settingsPopover'),
  settingsCloseBtn: document.getElementById('settingsCloseBtn'),
  modelSelect: document.getElementById('modelSelect'),
  workspaceSelect: document.getElementById('workspaceSelect'),
  langSelector: document.getElementById('langSelector'),
  pushToggleBtn: document.getElementById('pushToggleBtn'),
  pushStatusText: document.getElementById('pushStatusText'),
  pushTestBtn: document.getElementById('pushTestBtn'),
  pushHint: document.getElementById('pushHint'),
  settingsHandoffWrap: document.getElementById('settingsHandoffWrap'),
  settingsHandoffBtn: document.getElementById('settingsHandoffBtn'),
  usageOpenBtn: document.getElementById('usageOpenBtn'),
  usageModal: document.getElementById('usageModal'),
  usageRefreshBtn: document.getElementById('usageRefreshBtn'),
  usageCloseBtn: document.getElementById('usageCloseBtn'),
  usageModalBody: document.getElementById('usageModalBody'),
  handoffModal: document.getElementById('handoffModal'),
  handoffCloseBtn: document.getElementById('handoffCloseBtn'),
  handoffStatusBadge: document.getElementById('handoffStatusBadge'),
  handoffCharCount: document.getElementById('handoffCharCount'),
  handoffTextarea: document.getElementById('handoffTextarea'),
  handoffDoneBtn: document.getElementById('handoffDoneBtn'),
  handoffCopyBtn: document.getElementById('handoffCopyBtn'),

  chatScroll: document.getElementById('chatScroll'),
  emptyState: document.getElementById('emptyState'),
  activeConfigPills: document.getElementById('activeConfigPills'),
  messageList: document.getElementById('messageList'),
  scrollBottomBtn: document.getElementById('scrollBottomBtn'),

  liveToolBanner: document.getElementById('liveToolBanner'),
  liveToolText: document.getElementById('liveToolText'),
  slashMenu: document.getElementById('slashMenu'),
  modelPickerMenu: document.getElementById('modelPickerMenu'),
  queueBar: document.getElementById('queueBar'),
  activeModelChip: document.getElementById('activeModelChip'),
  activeModelChipLabel: document.getElementById('activeModelChipLabel'),
  effortSelector: document.getElementById('effortSelector'),
  modeSelector: document.getElementById('modeSelector'),
  attachmentBar: document.getElementById('attachmentBar'),
  fileUploadInput: document.getElementById('fileUploadInput'),
  attachBtn: document.getElementById('attachBtn'),
  slashBtn: document.getElementById('slashBtn'),
  composerForm: document.getElementById('composerForm'),
  promptInput: document.getElementById('promptInput'),
  sendBtn: document.getElementById('sendBtn'),
  stopBtn: document.getElementById('stopBtn'),

  rightPanelBackdrop: document.getElementById('rightPanelBackdrop'),
  rightPanel: document.getElementById('rightPanel'),
  rightPanelWorkspaceSelect: document.getElementById('rightPanelWorkspaceSelect'),
  rightPanelCloseBtn: document.getElementById('rightPanelCloseBtn'),
  rightPanelTabs: document.getElementById('rightPanelTabs'),
  tabMediaBadge: document.getElementById('tabMediaBadge'),
  tabGitBadge: document.getElementById('tabGitBadge'),

  panelPaneFiles: document.getElementById('panelPaneFiles'),
  panelPaneMedia: document.getElementById('panelPaneMedia'),
  panelPaneGit: document.getElementById('panelPaneGit'),
  panelPaneTerminal: document.getElementById('panelPaneTerminal'),

  filesUpBtn: document.getElementById('filesUpBtn'),
  filesBreadcrumb: document.getElementById('filesBreadcrumb'),
  filesRefreshBtn: document.getElementById('filesRefreshBtn'),
  filesContent: document.getElementById('filesContent'),

  mediaSummaryText: document.getElementById('mediaSummaryText'),
  mediaRefreshBtn: document.getElementById('mediaRefreshBtn'),
  chatArtifactsCount: document.getElementById('chatArtifactsCount'),
  artifactsContent: document.getElementById('artifactsContent'),
  projectMediaCount: document.getElementById('projectMediaCount'),
  projectMediaContent: document.getElementById('projectMediaContent'),

  gitBranchBadge: document.getElementById('gitBranchBadge'),
  gitSubtitle: document.getElementById('gitSubtitle'),
  gitRefreshBtn: document.getElementById('gitRefreshBtn'),
  gitContent: document.getElementById('gitContent'),

  terminalCwd: document.getElementById('terminalCwd'),
  terminalExitBadge: document.getElementById('terminalExitBadge'),
  terminalClearBtn: document.getElementById('terminalClearBtn'),
  terminalOutput: document.getElementById('terminalOutput'),
  terminalQuickChips: document.getElementById('terminalQuickChips'),
  terminalForm: document.getElementById('terminalForm'),
  terminalInput: document.getElementById('terminalInput'),
  terminalRunBtn: document.getElementById('terminalRunBtn'),
  terminalStopBtn: document.getElementById('terminalStopBtn'),

  videoModal: document.getElementById('videoModal'),
  videoModalTitle: document.getElementById('videoModalTitle'),
  videoModalDownload: document.getElementById('videoModalDownload'),
  videoModalPlayer: document.getElementById('videoModalPlayer'),
  videoModalCloseBtn: document.getElementById('videoModalCloseBtn'),

  lightbox: document.getElementById('lightbox'),
  lightboxTitle: document.getElementById('lightboxTitle'),
  lightboxDownload: document.getElementById('lightboxDownload'),
  lightboxImg: document.getElementById('lightboxImg'),
  lightboxCloseBtn: document.getElementById('lightboxCloseBtn'),

  docModal: document.getElementById('docModal'),
  docModalTitle: document.getElementById('docModalTitle'),
  docModalCopyBtn: document.getElementById('docModalCopyBtn'),
  docModalOpen: document.getElementById('docModalOpen'),
  docModalBody: document.getElementById('docModalBody'),
  docModalCloseBtn: document.getElementById('docModalCloseBtn'),

  toast: document.getElementById('toast'),
};

let toastTimer = null;
let searchDebounceTimer = null;
let codeBlockStore = [];
let liveCodeBlockStore = [];

/* ---------------- Utilities ---------------- */

function escapeHtml(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

let allowedLocalPathPrefixes = [];

const LOCAL_IMAGE_EXTS = new Set(['.png', '.jpg', '.jpeg', '.webp', '.gif', '.svg']);
const LOCAL_VIDEO_EXTS = new Set(['.mp4', '.mov', '.m4v', '.webm']);
const LOCAL_AUDIO_EXTS = new Set(['.mp3', '.wav', '.m4a', '.ogg', '.flac', '.aac']);
const LOCAL_BINARY_EXTS = new Set([
  '.pdf', '.zip', '.tar', '.gz', '.tgz', '.7z', '.rar',
  '.dmg', '.pkg', '.apk', '.ipa', '.exe', '.bin', '.wasm',
  '.sqlite', '.db', '.docx', '.xlsx', '.pptx',
]);

const HTML_ENTITY_MAP = {
  '&amp;': '&',
  '&quot;': '"',
  '&#39;': "'",
  '&lt;': '<',
  '&gt;': '>',
};

function decodeHtmlEntities(str) {
  return String(str ?? '').replace(
    /&(?:amp|quot|#39|lt|gt);/g,
    (entity) => HTML_ENTITY_MAP[entity]
  );
}

function extractLocalAllowedPath(rawUrl) {
  if (!rawUrl || typeof rawUrl !== 'string') return null;
  let cleaned = decodeHtmlEntities(rawUrl).trim();
  if (!cleaned) return null;

  // Strip trailing #... line-anchor (e.g. #L10-L20)
  cleaned = cleaned.replace(/#.*$/, '');
  // Strip file:// or file://localhost prefix
  cleaned = cleaned.replace(/^file:\/\/(?:localhost)?/i, '');

  try {
    cleaned = decodeURIComponent(cleaned);
  } catch {
    // keep raw if malformed percent-encoding
  }

  // Reject path traversal segments
  if (/(?:^|\/)\.\.(?:\/|$)/.test(cleaned)) {
    return null;
  }

  if (allowedLocalPathPrefixes.length > 0) {
    if (allowedLocalPathPrefixes.some((prefix) => cleaned.startsWith(prefix))) {
      return cleaned;
    }
    return null;
  }
  if (/^\/(?:Users|home)\/[^/]+\/(?:\.gemini\/antigravity(?:-cli)?\/|projects\/)/.test(cleaned)) {
    return cleaned;
  }
  return null;
}

function extractPathFromApiMediaUrl(rawUrl) {
  if (!rawUrl || typeof rawUrl !== 'string') return '';
  const decoded = decodeHtmlEntities(rawUrl).trim();
  if (!decoded.startsWith('/api/media')) return '';
  try {
    const parsed = new URL(decoded, 'http://local');
    if (parsed.pathname !== '/api/media') return '';
    return parsed.searchParams.get('path') || '';
  } catch {
    return '';
  }
}

function getLowerExt(pathOrName) {
  if (!pathOrName || typeof pathOrName !== 'string') return '';
  const clean = pathOrName.split(/[?#]/)[0];
  const lastSlash = clean.lastIndexOf('/');
  const fileName = lastSlash >= 0 ? clean.slice(lastSlash + 1) : clean;
  const dotIdx = fileName.lastIndexOf('.');
  if (dotIdx <= 0) return '';
  return fileName.slice(dotIdx).toLowerCase();
}

function classifyLocalMediaKind(pathOrName) {
  const ext = getLowerExt(pathOrName);
  if (LOCAL_IMAGE_EXTS.has(ext)) return 'image';
  if (LOCAL_VIDEO_EXTS.has(ext)) return 'video';
  return 'doc';
}

function sanitizeUrl(rawUrl) {
  if (!rawUrl || typeof rawUrl !== 'string') return '#';
  const trimmed = decodeHtmlEntities(rawUrl).trim();
  if (
    trimmed.startsWith('http://') ||
    trimmed.startsWith('https://') ||
    trimmed.startsWith('mailto:') ||
    trimmed.startsWith('/api/media')
  ) {
    return trimmed;
  }
  return '#';
}

function normalizeWorkspacePath(pathStr) {
  if (!pathStr || typeof pathStr !== 'string') return '';
  let cleaned = pathStr.trim().replace(/^file:\/\//, '');
  try {
    cleaned = decodeURIComponent(cleaned);
  } catch {
    // keep raw if malformed percent-encoding
  }
  return cleaned.replace(/\/+$/, '');
}

function basename(pathStr) {
  if (!pathStr || typeof pathStr !== 'string') return '';
  const cleaned = normalizeWorkspacePath(pathStr);
  const parts = cleaned.split('/');
  return parts[parts.length - 1] || cleaned;
}

function formatWorkspaceName(workspaces) {
  if (!Array.isArray(workspaces) || workspaces.length === 0) return '';
  return basename(workspaces[0]);
}

function conversationMatchesWorkspace(conv, ws) {
  if (!conv || !ws) return false;
  if (conv.project && ws.name && conv.project === ws.name) {
    return true;
  }
  const wsPath = normalizeWorkspacePath(ws.path);
  if (!wsPath || !Array.isArray(conv.workspaces)) return false;
  return conv.workspaces.some((raw) => {
    const p = normalizeWorkspacePath(raw);
    return p === wsPath || p.startsWith(`${wsPath}/`);
  });
}

function toTimestampMs(value) {
  if (!value) return 0;
  if (typeof value === 'number') {
    return value < 1e12 ? value * 1000 : value;
  }
  const parsed = Date.parse(value);
  return Number.isNaN(parsed) ? 0 : parsed;
}

function formatBytes(bytes) {
  if (!Number.isFinite(bytes) || bytes < 0) return '';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function formatRelativeTime(value) {
  if (!value) return '';
  let ms;
  if (typeof value === 'number') {
    ms = value < 1e12 ? value * 1000 : value;
  } else {
    const parsed = Date.parse(value);
    if (Number.isNaN(parsed)) return '';
    ms = parsed;
  }
  const diffSec = Math.max(0, Math.floor((Date.now() - ms) / 1000));
  if (diffSec < 45) return t('time.justNow');
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return t('time.minAgo', { n: diffMin });
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return t('time.hrAgo', { n: diffHr });
  const diffDay = Math.floor(diffHr / 24);
  if (diffDay === 1) return t('time.yesterday');
  if (diffDay < 7) return t('time.dayAgo', { n: diffDay });
  const d = new Date(ms);
  return d.toLocaleDateString(getLocale(), { day: 'numeric', month: 'short' });
}

function showToast(message, durationMs = 2400) {
  if (!message) return;
  el.toast.textContent = message;
  el.toast.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    el.toast.hidden = true;
  }, durationMs);
}

function isNearBottom(threshold = 120) {
  const { scrollTop, scrollHeight, clientHeight } = el.chatScroll;
  return scrollHeight - scrollTop - clientHeight <= threshold;
}

function scrollToBottom(instant = false) {
  el.chatScroll.scrollTo({
    top: el.chatScroll.scrollHeight,
    behavior: instant ? 'auto' : 'smooth',
  });
}

function computeConversationFingerprint(conv) {
  if (!conv || typeof conv !== 'object') return '';
  const msgs = Array.isArray(conv.messages) ? conv.messages : [];
  const last = msgs.length > 0 ? msgs[msgs.length - 1] : null;
  const lastStep = last && typeof last.stepIndex === 'number' ? last.stepIndex : -1;
  const lastContentLen = last && typeof last.content === 'string' ? last.content.length : 0;
  const lastThinkingLen = last && typeof last.thinking === 'string' ? last.thinking.length : 0;
  const lastToolsLen = last && Array.isArray(last.toolCalls) ? last.toolCalls.length : 0;
  const lastMediaLen = last && Array.isArray(last.media) ? last.media.length : 0;
  const total = typeof conv.totalMessages === 'number' ? conv.totalMessages : msgs.length;
  const artCount = Array.isArray(conv.artifacts) ? conv.artifacts.length : 0;
  return [
    conv.id || '',
    total,
    lastStep,
    lastContentLen,
    lastThinkingLen,
    lastToolsLen,
    lastMediaLen,
    artCount,
  ].join(':');
}

function captureScrollAnchor() {
  if (!el.chatScroll || !state.activeConversationId || el.messageList.hidden) {
    return null;
  }
  const scrollTop = el.chatScroll.scrollTop;
  const scrollHeight = el.chatScroll.scrollHeight;
  const distFromBottom = Math.max(0, scrollHeight - scrollTop);
  return {
    convId: state.activeConversationId,
    scrollTop,
    distFromBottom,
    wasNearBottom: isNearBottom(220),
    capturedAt: Date.now(),
  };
}

function cancelMediaBottomPin() {
  if (typeof state.mediaPinCleanup === 'function') {
    state.mediaPinCleanup();
    state.mediaPinCleanup = null;
  }
}

function pinScrollToBottomDuringMediaLoad(durationMs = 2500) {
  cancelMediaBottomPin();
  if (!el.chatScroll || !el.messageList) return;

  let active = true;
  const onUserScrollIntent = () => {
    if (!active) return;
    cancelMediaBottomPin();
  };

  const snapBottom = () => {
    if (!active) return;
    el.chatScroll.scrollTop = el.chatScroll.scrollHeight;
    updateScrollButton();
  };

  const mediaNodes = Array.from(el.messageList.querySelectorAll('img, video'));
  const bound = [];
  for (const node of mediaNodes) {
    const evName = node.tagName === 'VIDEO' ? 'loadedmetadata' : 'load';
    if (node.tagName === 'IMG' && node.complete) continue;
    if (node.tagName === 'VIDEO' && node.readyState >= 1) continue;
    node.addEventListener(evName, snapBottom, { once: true });
    bound.push([node, evName]);
  }

  el.chatScroll.addEventListener('touchstart', onUserScrollIntent, { passive: true, once: true });
  el.chatScroll.addEventListener('wheel', onUserScrollIntent, { passive: true, once: true });
  el.chatScroll.addEventListener('pointerdown', onUserScrollIntent, { passive: true, once: true });

  const timer = setTimeout(() => {
    cancelMediaBottomPin();
  }, durationMs);

  state.mediaPinCleanup = () => {
    active = false;
    clearTimeout(timer);
    el.chatScroll.removeEventListener('touchstart', onUserScrollIntent);
    el.chatScroll.removeEventListener('wheel', onUserScrollIntent);
    el.chatScroll.removeEventListener('pointerdown', onUserScrollIntent);
    for (const [node, evName] of bound) {
      node.removeEventListener(evName, snapBottom);
    }
  };
}

function restoreScrollAnchor(anchor, { pinMedia = false } = {}) {
  if (!anchor || anchor.convId !== state.activeConversationId) return;
  if (!el.chatScroll || el.messageList.hidden) return;

  if (anchor.wasNearBottom) {
    scrollToBottom(true);
    requestAnimationFrame(() => {
      if (state.activeConversationId === anchor.convId) {
        scrollToBottom(true);
        updateScrollButton();
      }
    });
    if (pinMedia) {
      pinScrollToBottomDuringMediaLoad();
    }
  } else {
    const targetTop = Math.max(0, el.chatScroll.scrollHeight - anchor.distFromBottom);
    el.chatScroll.scrollTop = targetTop;
    requestAnimationFrame(() => {
      if (state.activeConversationId === anchor.convId) {
        el.chatScroll.scrollTop = Math.max(0, el.chatScroll.scrollHeight - anchor.distFromBottom);
        updateScrollButton();
      }
    });
  }
}

function updateScrollButton() {
  const shouldShow = !el.messageList.hidden && !isNearBottom(200);
  el.scrollBottomBtn.hidden = !shouldShow;
}

/* ---------------- Safe Markdown Renderer ---------------- */

function applyInlineFormatting(str) {
  let out = str;
  out = out.replace(/\*\*\*([^*]+)\*\*\*/g, '<strong><em>$1</em></strong>');
  out = out.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  out = out.replace(/__([^_]+)__/g, '<strong>$1</strong>');
  out = out.replace(/\*([^*\n]+)\*/g, '<em>$1</em>');
  out = out.replace(/~~([^~]+)~~/g, '<del>$1</del>');
  return out;
}

function renderInlineMarkdown(escapedLine) {
  const inlineCodes = [];
  const inlineTokens = [];
  const pushToken = (html) => {
    const idx = inlineTokens.length;
    inlineTokens.push(html);
    return `\x00MD${idx}\x00`;
  };

  let text = escapedLine.replace(/`([^`]+)`/g, (_, code) => {
    const idx = inlineCodes.length;
    inlineCodes.push(`<code class="inline-code">${code}</code>`);
    return `\x00IC${idx}\x00`;
  });

  // 1. Markdown images: ![alt](url)
  text = text.replace(
    /!\[([^\]]*)\]\(((?:file:\/\/|\/(?:Users|home)\/|\/api\/media)[^)\n]+|[^)\s]+)\)/g,
    (_, alt, rawUrl) => {
      const decodedUrl = decodeHtmlEntities(rawUrl).trim();
      const localPath = extractLocalAllowedPath(decodedUrl);
      if (localPath) {
        const mediaUrl = `/api/media?path=${encodeURIComponent(localPath)}`;
        const name = basename(localPath) || t('common.image');
        const kind = classifyLocalMediaKind(localPath);
        const safeMediaUrl = escapeHtml(mediaUrl);
        const safeTitle = escapeHtml(name);
        if (kind === 'video') {
          const label = alt || safeTitle;
          return pushToken(
            `<a href="${safeMediaUrl}" class="md-local-link" data-local-kind="video" data-media-url="${safeMediaUrl}" data-media-title="${safeTitle}">${label}</a>`
          );
        }
        return pushToken(
          `<img class="md-inline-img" src="${safeMediaUrl}" alt="${alt || safeTitle}" loading="lazy" data-lightbox-src="${safeMediaUrl}" data-lightbox-title="${safeTitle}">`
        );
      }

      const safeUrl = sanitizeUrl(decodedUrl);
      if (
        safeUrl !== '#' &&
        (safeUrl.startsWith('https://') ||
          safeUrl.startsWith('http://') ||
          safeUrl.startsWith('/api/media'))
      ) {
        const mediaPath = extractPathFromApiMediaUrl(safeUrl);
        const titleText =
          (mediaPath ? basename(mediaPath) : decodeHtmlEntities(alt) || basename(safeUrl)) ||
          t('common.image');
        const safeHref = escapeHtml(safeUrl);
        const safeTitle = escapeHtml(titleText);
        if (mediaPath && classifyLocalMediaKind(mediaPath) === 'video') {
          const label = alt || safeTitle;
          return pushToken(
            `<a href="${safeHref}" class="md-local-link" data-local-kind="video" data-media-url="${safeHref}" data-media-title="${safeTitle}">${label}</a>`
          );
        }
        return pushToken(
          `<img class="md-inline-img" src="${safeHref}" alt="${alt || safeTitle}" loading="lazy" data-lightbox-src="${safeHref}" data-lightbox-title="${safeTitle}">`
        );
      }

      return pushToken(`<span class="md-plain-link">${alt || escapeHtml(decodedUrl)}</span>`);
    }
  );

  // 2. Markdown links: [label](url)
  text = text.replace(
    /\[([^\]]+)\]\(((?:file:\/\/|\/(?:Users|home)\/|\/api\/media)[^)\n]+|[^)\s]+)\)/g,
    (_, rawLabel, rawUrl) => {
      const decodedUrl = decodeHtmlEntities(rawUrl).trim();
      const formattedLabel = applyInlineFormatting(rawLabel);
      const isSingleImgToken = /^\s*\x00MD(\d+)\x00\s*$/.test(rawLabel);

      const localPath = extractLocalAllowedPath(decodedUrl);
      if (localPath) {
        const kind = classifyLocalMediaKind(localPath);
        if (isSingleImgToken && kind === 'image') {
          return rawLabel.trim();
        }
        const mediaUrl = `/api/media?path=${encodeURIComponent(localPath)}`;
        const name = basename(localPath) || t('common.file');
        const safeMediaUrl = escapeHtml(mediaUrl);
        const safeTitle = escapeHtml(name);
        if (kind === 'image' || kind === 'video') {
          return pushToken(
            `<a href="${safeMediaUrl}" class="md-local-link" data-local-kind="${kind}" data-media-url="${safeMediaUrl}" data-media-title="${safeTitle}">${formattedLabel}</a>`
          );
        }
        return pushToken(
          `<a href="${safeMediaUrl}" class="md-local-link" data-local-kind="doc" data-media-url="${safeMediaUrl}" data-local-path="${escapeHtml(localPath)}" data-media-title="${safeTitle}">${formattedLabel}</a>`
        );
      }

      if (decodedUrl.startsWith('/api/media')) {
        const mediaPath = extractPathFromApiMediaUrl(decodedUrl);
        const kind = classifyLocalMediaKind(mediaPath || decodedUrl);
        if (isSingleImgToken && kind === 'image') {
          return rawLabel.trim();
        }
        const name = basename(mediaPath) || 'Medya';
        const safeMediaUrl = escapeHtml(decodedUrl);
        const safeTitle = escapeHtml(name);
        const localPathAttr = mediaPath ? ` data-local-path="${escapeHtml(mediaPath)}"` : '';
        return pushToken(
          `<a href="${safeMediaUrl}" class="md-local-link" data-local-kind="${kind}" data-media-url="${safeMediaUrl}"${localPathAttr} data-media-title="${safeTitle}">${formattedLabel}</a>`
        );
      }

      const sanitized = sanitizeUrl(decodedUrl);
      if (sanitized === '#') {
        return pushToken(`<span class="md-plain-link">${formattedLabel}</span>`);
      }

      return pushToken(
        `<a href="${escapeHtml(sanitized)}" target="_blank" rel="noopener noreferrer">${formattedLabel}</a>`
      );
    }
  );

  // 3. Bold, Italic & Strikethrough
  text = applyInlineFormatting(text);

  // 4. Restore markdown tokens (twice in case a link wrapped an inline image token)
  text = text.replace(/\x00MD(\d+)\x00/g, (_, idx) => inlineTokens[Number(idx)] || '');
  text = text.replace(/\x00MD(\d+)\x00/g, (_, idx) => inlineTokens[Number(idx)] || '');

  // 5. Restore inline code
  text = text.replace(/\x00IC(\d+)\x00/g, (_, idx) => inlineCodes[Number(idx)] || '');
  return text;
}

function renderMarkdown(raw, { liveStream = false } = {}) {
  if (!raw) return '';
  if (liveStream) {
    liveCodeBlockStore = [];
  }
  const source = String(raw).replace(/\r\n/g, '\n');

  // 1. Extract fenced code blocks before escaping so raw code can be copied cleanly
  const fences = [];
  const withPlaceholders = source.replace(/```([a-zA-Z0-9_+-]*)\n?([\s\S]*?)```/g, (_, lang, code) => {
    const cleanCode = code.replace(/\n$/, '');
    let storeId;
    if (liveStream) {
      storeId = `live:${liveCodeBlockStore.length}`;
      liveCodeBlockStore.push(cleanCode);
    } else {
      storeId = String(codeBlockStore.length);
      codeBlockStore.push(cleanCode);
    }
    const label = escapeHtml(lang || t('common.code'));
    const html =
      `<div class="code-block">` +
        `<div class="code-header">` +
          `<span class="code-lang">${label}</span>` +
          `<button type="button" class="code-copy-btn" data-copy-id="${storeId}">${escapeHtml(t('common.copy'))}</button>` +
        `</div>` +
        `<pre><code>${escapeHtml(cleanCode)}</code></pre>` +
      `</div>`;
    const idx = fences.length;
    fences.push(html);
    return `\n\x00CB${idx}\x00\n`;
  });

  // 2. Escape all remaining HTML to prevent XSS
  const escaped = escapeHtml(withPlaceholders);
  const lines = escaped.split('\n');
  const out = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];
    const trimmed = line.trim();

    if (!trimmed) {
      i++;
      continue;
    }

    // Code block placeholder
    const cbMatch = trimmed.match(/^\x00CB(\d+)\x00$/);
    if (cbMatch) {
      out.push(fences[Number(cbMatch[1])] || '');
      i++;
      continue;
    }

    // Heading
    const headingMatch = trimmed.match(/^(#{1,6})\s+(.+)$/);
    if (headingMatch) {
      const level = headingMatch[1].length;
      out.push(`<h${level}>${renderInlineMarkdown(headingMatch[2])}</h${level}>`);
      i++;
      continue;
    }

    // Horizontal rule
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      out.push('<hr>');
      i++;
      continue;
    }

    // Blockquote
    if (trimmed.startsWith('&gt;')) {
      const quoteLines = [];
      while (i < lines.length && lines[i].trim().startsWith('&gt;')) {
        quoteLines.push(renderInlineMarkdown(lines[i].trim().replace(/^&gt;\s?/, '')));
        i++;
      }
      out.push(`<blockquote>${quoteLines.join('<br>')}</blockquote>`);
      continue;
    }

    // Pipe table
    if (
      trimmed.includes('|') &&
      i + 1 < lines.length &&
      /^\s*\|?[\s:-]+\|[\s|:-]*$/.test(lines[i + 1].trim())
    ) {
      const parseRow = (rowStr) =>
        rowStr
          .trim()
          .replace(/^\|/, '')
          .replace(/\|$/, '')
          .split('|')
          .map((cell) => cell.trim());

      const headers = parseRow(line);
      i += 2; // skip header and separator
      const rows = [];
      while (i < lines.length && lines[i].trim().includes('|')) {
        rows.push(parseRow(lines[i]));
        i++;
      }
      const thead = `<thead><tr>${headers.map((h) => `<th>${renderInlineMarkdown(h)}</th>`).join('')}</tr></thead>`;
      const tbody = `<tbody>${rows
        .map((r) => `<tr>${r.map((c) => `<td>${renderInlineMarkdown(c)}</td>`).join('')}</tr>`)
        .join('')}</tbody>`;
      out.push(`<div class="table-wrap"><table>${thead}${tbody}</table></div>`);
      continue;
    }

    // Unordered list
    if (/^[-*+]\s+/.test(trimmed)) {
      const items = [];
      while (i < lines.length && /^[-*+]\s+/.test(lines[i].trim())) {
        items.push(`<li>${renderInlineMarkdown(lines[i].trim().replace(/^[-*+]\s+/, ''))}</li>`);
        i++;
      }
      out.push(`<ul>${items.join('')}</ul>`);
      continue;
    }

    // Ordered list
    if (/^\d+\.\s+/.test(trimmed)) {
      const items = [];
      while (i < lines.length && /^\d+\.\s+/.test(lines[i].trim())) {
        items.push(`<li>${renderInlineMarkdown(lines[i].trim().replace(/^\d+\.\s+/, ''))}</li>`);
        i++;
      }
      out.push(`<ol>${items.join('')}</ol>`);
      continue;
    }

    // Paragraph
    const paraLines = [];
    while (
      i < lines.length &&
      lines[i].trim() &&
      !/^\x00CB\d+\x00$/.test(lines[i].trim()) &&
      !/^#{1,6}\s+/.test(lines[i].trim()) &&
      !/^(-{3,}|\*{3,}|_{3,})$/.test(lines[i].trim()) &&
      !lines[i].trim().startsWith('&gt;') &&
      !/^[-*+]\s+/.test(lines[i].trim()) &&
      !/^\d+\.\s+/.test(lines[i].trim())
    ) {
      paraLines.push(renderInlineMarkdown(lines[i]));
      i++;
    }
    out.push(`<p>${paraLines.join('<br>')}</p>`);
  }

  return out.join('');
}

/* ---------------- API Helpers ---------------- */

async function fetchJson(url, options = {}) {
  const res = await fetch(url, {
    headers: { Accept: 'application/json', ...(options.headers || {}) },
    ...options,
  });
  if (!res.ok) {
    let errMsg = t('common.serverError', { status: res.status });
    try {
      const body = await res.json();
      if (body?.error || body?.message) errMsg = body.error || body.message;
    } catch {
      // ignore
    }
    throw new Error(errMsg);
  }
  return res.json();
}

async function checkHealth() {
  try {
    const data = await fetchJson('/api/health');
    if (Array.isArray(data?.allowedPathPrefixes) && data.allowedPathPrefixes.length > 0) {
      allowedLocalPathPrefixes = data.allowedPathPrefixes.filter((p) => typeof p === 'string' && p.length > 0);
    }
    el.healthStatus.classList.remove('offline');
    el.healthStatus.classList.add('online');
    const textEl = el.healthStatus.querySelector('.status-text');
    textEl.textContent = data.agyAvailable ? t('health.connected') : t('health.noCli');
  } catch {
    el.healthStatus.classList.remove('online');
    el.healthStatus.classList.add('offline');
    const textEl = el.healthStatus.querySelector('.status-text');
    textEl.textContent = t('health.offline');
  }
}

async function loadWorkspaces() {
  try {
    const data = await fetchJson('/api/workspaces');
    state.workspaces = Array.isArray(data?.workspaces) ? data.workspaces : [];
    state.workspacesLoaded = true;
    if (!state.selectedWorkspace && state.workspaces.length > 0) {
      state.selectedWorkspace = normalizeWorkspacePath(state.workspaces[0].path);
      localStorage.setItem(STORAGE_KEYS.workspace, state.selectedWorkspace);
    }
    renderWorkspaceSelect();
    renderActiveConfigPills();
    renderConversationList();
    syncRightPanelForWorkspace();
    return state.workspaces;
  } catch {
    state.workspacesLoaded = true;
    renderConversationList();
    return state.workspaces;
  }
}

async function loadModelsAndWorkspaces() {
  const [modelsRes] = await Promise.allSettled([
    fetchJson('/api/models'),
    loadWorkspaces(),
  ]);

  if (modelsRes.status === 'fulfilled' && modelsRes.value) {
    const data = modelsRes.value;
    state.models = Array.isArray(data.models) ? data.models : [];
    state.modelsLoaded = true;
    state.defaultModel = typeof data.defaultModel === 'string' ? data.defaultModel.trim() : '';
    const rawDefaultEffort = typeof data.defaultEffort === 'string' ? data.defaultEffort.trim().toLowerCase() : '';
    state.defaultEffort = VALID_EFFORTS.has(rawDefaultEffort) ? rawDefaultEffort : '';

    // Initialize selectedModel from backend defaultModel when unset or no longer listed
    const hasCurrentInList =
      Boolean(state.selectedModel) &&
      (state.models.length === 0 || state.models.some((m) => m.id === state.selectedModel));
    if (!hasCurrentInList) {
      const fallbackNeon = state.models.find((m) => m.id === 'gemini-4-neon-high') ||
        state.models.find((m) => m.id.startsWith('gemini-4-neon'));
      state.selectedModel =
        state.defaultModel || fallbackNeon?.id || state.models[0]?.id || '';
    }

    // Keep effort tightly synced with the active model's effort suffix or defaultEffort
    const modelSuffixEffort = parseEffortFromModelId(state.selectedModel);
    if (modelSuffixEffort) {
      state.selectedEffort = modelSuffixEffort;
    } else if (!state.selectedEffort || !VALID_EFFORTS.has(state.selectedEffort)) {
      state.selectedEffort = state.defaultEffort || 'high';
    }

    renderModelSelect();
    renderEffortSelector();
    if (state.modelPickerOpen) {
      renderModelPicker();
    }
  } else {
    state.modelsLoaded = true;
    if (!state.selectedEffort) {
      state.selectedEffort = 'high';
      renderEffortSelector();
    }
  }

  renderActiveConfigPills();
}

async function loadConversations(query = state.searchQuery) {
  try {
    const params = new URLSearchParams({ limit: '500' });
    if (query && query.trim()) params.set('q', query.trim());
    const data = await fetchJson(`/api/conversations?${params.toString()}`);
    const nextConvs = Array.isArray(data?.conversations) ? data.conversations : [];
    if (!query && nextConvs.length === 0 && state.conversations.length > 0) {
      return;
    }
    state.conversations = nextConvs;
    state.conversationsLoaded = true;
    renderConversationList();
  } catch (err) {
    el.conversationList.innerHTML = `<div class="list-placeholder">${escapeHtml(t('drawer.chatsLoadFailed', { message: err.message }))}</div>`;
  }
}

async function openConversation(id, { closeDrawerOnMobile = true } = {}) {
  if (!id) return;
  state.panelWorkspaceOverride = '';
  if (state.activeConversationId && state.activeConversationId !== id && state.messageQueue.length > 0) {
    state.messageQueue = [];
    renderQueueBar();
  }
  if (state.watchConversationId !== id) {
    stopConversationWatch();
  }
  if (state.activeJobId && state.activeJobConversationId !== id) {
    detachActiveJobPolling();
  }
  state.activeConversationId = id;
  state.hasMoreMessages = false;
  state.oldestStepIndex = -1;
  state.totalMessages = 0;
  state.isLoadingOlder = false;

  if (location.hash !== `#c=${encodeURIComponent(id)}`) {
    history.replaceState(null, '', `#c=${encodeURIComponent(id)}`);
  }
  renderConversationList();
  if (closeDrawerOnMobile) closeDrawer();

  el.emptyState.hidden = true;
  el.messageList.hidden = false;
  el.messageList.innerHTML = `<div class="list-placeholder">${escapeHtml(t('chat.loading'))}</div>`;

  try {
    const conv = await fetchJson(
      `/api/conversations/${encodeURIComponent(id)}?tail=${MESSAGE_PAGE_SIZE}`
    );
    if (state.activeConversationId !== id) return; // user switched away
    state.activeConversation = conv;
    state.lastRenderedConvSig = computeConversationFingerprint(conv);
    state.backgroundScrollAnchor = null;
    state.hasMoreMessages = Boolean(conv.hasMore);
    state.oldestStepIndex =
      typeof conv.oldestStepIndex === 'number' ? conv.oldestStepIndex : -1;
    state.totalMessages =
      typeof conv.totalMessages === 'number'
        ? conv.totalMessages
        : Array.isArray(conv.messages)
          ? conv.messages.length
          : 0;
    updateTopbarForConversation(conv);
    renderMessages(conv.messages || [], { hasMore: state.hasMoreMessages });
    renderArtifactsSheet(conv);
    scrollToBottom(true);
    requestAnimationFrame(() => {
      if (state.activeConversationId === id) {
        scrollToBottom(true);
        updateScrollButton();
      }
    });
    pinScrollToBottomDuringMediaLoad();
    updateScrollButton();
    syncRightPanelForWorkspace();

    const resumed = await checkAndResumeActiveJob(id);
    if (state.activeConversationId !== id) return;
    if (!resumed && !state.isStreaming) {
      startConversationWatch(id);
    }
  } catch (err) {
    el.messageList.innerHTML = `<div class="error-banner">${escapeHtml(t('chat.loadFailed', { message: err.message }))}</div>`;
  }
}

async function loadOlderMessages() {
  const convId = state.activeConversationId;
  if (!convId || !state.hasMoreMessages || state.isLoadingOlder) return;

  const btn = el.messageList.querySelector('.load-older-btn');
  state.isLoadingOlder = true;
  if (btn) {
    btn.disabled = true;
    btn.textContent = t('common.loading');
  }

  try {
    const params = new URLSearchParams({ tail: String(MESSAGE_PAGE_SIZE) });
    if (typeof state.oldestStepIndex === 'number' && state.oldestStepIndex >= 0) {
      params.set('before', String(state.oldestStepIndex));
    }
    const data = await fetchJson(
      `/api/conversations/${encodeURIComponent(convId)}?${params.toString()}`
    );
    if (state.activeConversationId !== convId) return;

    const olderMessages = Array.isArray(data?.messages) ? data.messages : [];
    state.hasMoreMessages = Boolean(data?.hasMore) && olderMessages.length > 0;
    if (typeof data?.oldestStepIndex === 'number' && data.oldestStepIndex >= 0) {
      state.oldestStepIndex = data.oldestStepIndex;
    }

    if (state.activeConversation) {
      const existing = Array.isArray(state.activeConversation.messages)
        ? state.activeConversation.messages
        : [];
      const existingIndices = new Set(existing.map((m) => m.stepIndex));
      const uniqueOlder = olderMessages.filter((m) => !existingIndices.has(m.stepIndex));
      state.activeConversation.messages = [...uniqueOlder, ...existing];

      const frag = buildMessagesFragment(uniqueOlder);

      const prevScrollHeight = el.chatScroll.scrollHeight;
      const prevScrollTop = el.chatScroll.scrollTop;
      const prevBehavior = el.chatScroll.style.scrollBehavior;
      el.chatScroll.style.scrollBehavior = 'auto';

      const loadOlderWrap = el.messageList.querySelector('.load-older-wrap');
      if (state.hasMoreMessages) {
        if (loadOlderWrap) {
          loadOlderWrap.insertAdjacentElement('afterend', document.createElement('span'));
          const marker = loadOlderWrap.nextSibling;
          el.messageList.insertBefore(frag, marker);
          marker.remove();
        } else {
          el.messageList.prepend(createLoadOlderElement(), frag);
        }
      } else {
        if (loadOlderWrap) loadOlderWrap.remove();
        el.messageList.prepend(frag);
      }

      const newScrollHeight = el.chatScroll.scrollHeight;
      el.chatScroll.scrollTop = prevScrollTop + (newScrollHeight - prevScrollHeight);
      el.chatScroll.style.scrollBehavior = prevBehavior;

      renderArtifactsSheet(state.activeConversation);
    }
  } catch (err) {
    showToast(t('chat.loadOlderFailed', { message: err.message }));
  } finally {
    state.isLoadingOlder = false;
    const currentBtn = el.messageList.querySelector('.load-older-btn');
    if (currentBtn && state.hasMoreMessages) {
      currentBtn.disabled = false;
      currentBtn.textContent = t('chat.loadOlder');
    }
  }
}

/* ---------------- Rendering ---------------- */

function renderModelSelect() {
  const current = state.selectedModel;
  el.modelSelect.innerHTML = '';
  if (state.models.length === 0) {
    const opt = document.createElement('option');
    opt.value = current || '';
    opt.textContent = current || (state.modelsLoaded ? t('settings.modelNotFound') : t('common.loading'));
    opt.selected = true;
    el.modelSelect.appendChild(opt);
    renderActiveModelChip();
    return;
  }
  let matched = false;
  for (const m of state.models) {
    const opt = document.createElement('option');
    opt.value = m.id;
    opt.textContent = m.label || m.id;
    if (m.id === current) {
      opt.selected = true;
      matched = true;
    }
    el.modelSelect.appendChild(opt);
  }
  if (current && !matched) {
    const opt = document.createElement('option');
    opt.value = current;
    opt.textContent = current;
    opt.selected = true;
    el.modelSelect.prepend(opt);
  }
  renderActiveModelChip();
}

function renderWorkspaceSelect() {
  const current = normalizeWorkspacePath(state.selectedWorkspace);
  el.workspaceSelect.innerHTML = `<option value="">${escapeHtml(t('settings.defaultDir'))}</option>`;
  for (const w of state.workspaces) {
    const normPath = normalizeWorkspacePath(w.path);
    const opt = document.createElement('option');
    opt.value = normPath;
    opt.textContent = w.name || basename(normPath);
    if (normPath === current) opt.selected = true;
    el.workspaceSelect.appendChild(opt);
  }
  renderRightPanelWorkspaceSelect();
}

function renderRightPanelWorkspaceSelect() {
  if (!el.rightPanelWorkspaceSelect) return;
  const activeWs = getActiveWorkspacePath();
  el.rightPanelWorkspaceSelect.innerHTML = '';
  if (state.workspaces.length === 0) {
    const emptyOpt = document.createElement('option');
    emptyOpt.value = '';
    emptyOpt.textContent = t('panel.noProjectFound');
    el.rightPanelWorkspaceSelect.appendChild(emptyOpt);
    return;
  }
  let matched = false;
  for (const w of state.workspaces) {
    const normPath = normalizeWorkspacePath(w.path);
    const opt = document.createElement('option');
    opt.value = normPath;
    opt.textContent = `📁 ${w.name || basename(normPath)}`;
    if (normPath === activeWs) {
      opt.selected = true;
      matched = true;
    }
    el.rightPanelWorkspaceSelect.appendChild(opt);
  }
  if (activeWs && !matched) {
    const opt = document.createElement('option');
    opt.value = activeWs;
    opt.textContent = `📁 ${basename(activeWs)}`;
    opt.selected = true;
    el.rightPanelWorkspaceSelect.prepend(opt);
  } else if (!activeWs) {
    const placeholder = document.createElement('option');
    placeholder.value = '';
    placeholder.textContent = t('panel.selectProjectPlaceholder');
    placeholder.selected = true;
    el.rightPanelWorkspaceSelect.prepend(placeholder);
  }
}

function renderActiveConfigPills() {
  const pills = [];
  const normSelected = normalizeWorkspacePath(state.selectedWorkspace);
  const ws = state.workspaces.find((w) => normalizeWorkspacePath(w.path) === normSelected);
  if (ws || normSelected) {
    const wsLabel = ws ? ws.name || basename(ws.path) : basename(normSelected);
    pills.push(`<span class="config-pill">${escapeHtml(t('empty.configProject'))}: <strong>${escapeHtml(wsLabel)}</strong></span>`);
  }
  if (state.selectedModel) {
    const baseName = getCleanBaseModelName(state.selectedModel);
    pills.push(`<span class="config-pill">${escapeHtml(t('empty.configModel'))}: <strong>${escapeHtml(baseName)}</strong></span>`);
  }
  if (state.selectedEffort) {
    pills.push(`<span class="config-pill">${escapeHtml(t('empty.configEffort'))}: <strong>${escapeHtml(formatEffortLabel(state.selectedEffort))}</strong></span>`);
  }
  if (state.selectedMode) {
    const modeLabel = state.selectedMode === 'plan' ? 'Plan' : 'Accept Edits';
    pills.push(`<span class="config-pill">${escapeHtml(t('empty.configMode'))}: <strong>${escapeHtml(modeLabel)}</strong></span>`);
  }
  el.activeConfigPills.innerHTML = pills.join('');
  renderActiveModelChip();
}

function buildProjectGroups() {
  const queryLower = state.searchQuery.trim().toLowerCase();
  const seenNames = new Set();
  const groups = [];

  for (const ws of state.workspaces) {
    const normPath = normalizeWorkspacePath(ws.path || '');
    const name = ws.name || basename(normPath);
    if (!name || seenNames.has(name)) continue;
    seenNames.add(name);

    const matchedConvs = state.conversations
      .filter((c) => conversationMatchesWorkspace(c, { name, path: normPath }))
      .sort((a, b) => toTimestampMs(b.lastModified) - toTimestampMs(a.lastModified));

    if (queryLower && !name.toLowerCase().includes(queryLower) && matchedConvs.length === 0) {
      continue;
    }

    const maxLastModified = matchedConvs.length > 0 ? toTimestampMs(matchedConvs[0].lastModified) : 0;

    groups.push({
      key: name,
      name,
      path: normPath,
      conversations: matchedConvs,
      maxLastModified,
    });
  }

  for (const g of groups) {
    g.conversations.sort((a, b) => {
      const ta = Date.parse(a.lastModified || '') || 0;
      const tb = Date.parse(b.lastModified || '') || 0;
      return tb - ta;
    });
  }

  groups.sort((a, b) => {
    if (b.maxLastModified !== a.maxLastModified) {
      return b.maxLastModified - a.maxLastModified;
    }
    return a.name.localeCompare(b.name, getLang());
  });

  return groups;
}

function createProjectGroupElement(group, { isCollapsed, hasActive }) {
  const section = document.createElement('section');
  const isEmpty = group.conversations.length === 0;
  section.className =
    `project-group` +
    `${isCollapsed ? ' collapsed' : ''}` +
    `${hasActive ? ' has-active' : ''}` +
    `${isEmpty ? ' is-empty-group' : ''}`;
  section.dataset.projectKey = group.key;

  const header = document.createElement('div');
  header.className = 'project-header';

  const toggleBtn = document.createElement('button');
  toggleBtn.type = 'button';
  toggleBtn.className = 'project-toggle';
  toggleBtn.dataset.projectKey = group.key;
  toggleBtn.setAttribute('aria-expanded', String(!isCollapsed));
  toggleBtn.innerHTML =
    `<span class="project-chevron" aria-hidden="true">${isCollapsed ? '▸' : '▾'}</span>` +
    `<svg class="project-folder-icon" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` +
      `<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>` +
    `</svg>` +
    `<span class="project-name">${escapeHtml(group.name)}</span>` +
    `<span class="project-count">${group.conversations.length}</span>`;

  const newBtn = document.createElement('button');
  newBtn.type = 'button';
  newBtn.className = 'project-new-btn';
  newBtn.dataset.projectPath = group.path || '';
  newBtn.dataset.projectName = group.name;
  const newChatLabel = t('drawer.newChatInProject', { name: group.name });
  newBtn.setAttribute('aria-label', newChatLabel);
  newBtn.title = newChatLabel;
  newBtn.innerHTML =
    `<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.3" stroke-linecap="round">` +
      `<path d="M12 5v14M5 12h14"/>` +
    `</svg>`;

  header.appendChild(toggleBtn);
  header.appendChild(newBtn);
  section.appendChild(header);

  const listWrap = document.createElement('div');
  listWrap.className = 'project-convs';

  if (isEmpty) {
    const emptyHint = document.createElement('div');
    emptyHint.className = 'project-empty-hint';
    emptyHint.textContent = t('drawer.noChatsYet');
    listWrap.appendChild(emptyHint);
  } else {
    for (const c of group.conversations) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = `conv-item${c.id === state.activeConversationId ? ' active' : ''}`;
      btn.dataset.convId = c.id;

      const titleText = (c.title || c.preview || t('drawer.untitledChat')).trim();
      const relTime = formatRelativeTime(c.lastModified);

      btn.innerHTML =
        `<span class="conv-title">${escapeHtml(titleText)}</span>` +
        `<span class="conv-meta">` +
          `<span class="conv-time">${escapeHtml(relTime)}</span>` +
        `</span>`;
      listWrap.appendChild(btn);
    }
  }

  section.appendChild(listWrap);
  return section;
}

function renderConversationList() {
  if (!state.workspacesLoaded && !state.conversationsLoaded) {
    el.conversationList.innerHTML = `<div class="list-placeholder">${escapeHtml(t('drawer.loadingProjects'))}</div>`;
    return;
  }

  const groups = buildProjectGroups();
  const isSearching = state.searchQuery.trim().length > 0;

  if (groups.length === 0) {
    el.conversationList.innerHTML = isSearching
      ? `<div class="list-placeholder">${escapeHtml(t('drawer.noProjectsSearch'))}</div>`
      : `<div class="list-placeholder">${escapeHtml(t('drawer.noProjectsEmpty'))}</div>`;
    return;
  }

  const frag = document.createDocumentFragment();
  const normSelectedWs = normalizeWorkspacePath(state.selectedWorkspace);

  groups.forEach((group, idx) => {
    const hasActiveConv = group.conversations.some((c) => c.id === state.activeConversationId);
    const isActiveWorkspace =
      !state.activeConversationId && Boolean(normSelectedWs) && group.path === normSelectedWs;
    const hasActive = hasActiveConv || isActiveWorkspace;

    let isCollapsed;
    if (isSearching) {
      isCollapsed = false;
    } else if (Object.prototype.hasOwnProperty.call(state.collapsedProjects, group.key)) {
      isCollapsed = Boolean(state.collapsedProjects[group.key]);
    } else {
      isCollapsed = !(hasActive || (group.conversations.length > 0 && idx < 3));
    }
    frag.appendChild(createProjectGroupElement(group, { isCollapsed, hasActive }));
  });

  el.conversationList.innerHTML = '';
  el.conversationList.appendChild(frag);
}

function updateTopbarForConversation(conv) {
  if (!conv) {
    el.chatTitle.textContent = t('topbar.newChat');
    if (el.renameChatBtn) el.renameChatBtn.hidden = true;
    const wsName = state.selectedWorkspace ? basename(state.selectedWorkspace) : '';
    if (wsName) {
      el.chatWorkspaceBadge.textContent = wsName;
      el.chatWorkspaceBadge.hidden = false;
    } else {
      el.chatWorkspaceBadge.hidden = true;
    }
    updateArtifactsBadge(0);
    updateHandoffButtonsVisibility();
    return;
  }

  el.chatTitle.textContent = conv.title || t('topbar.chat');
  if (el.renameChatBtn) el.renameChatBtn.hidden = !state.activeConversationId;
  const wsName = conv.project || formatWorkspaceName(conv.workspaces);
  if (wsName) {
    el.chatWorkspaceBadge.textContent = wsName;
    el.chatWorkspaceBadge.hidden = false;
  } else {
    el.chatWorkspaceBadge.hidden = true;
  }
  updateHandoffButtonsVisibility();
}

function openRenameChatModal() {
  if (!state.activeConversationId || !el.renameChatModal || !el.renameChatInput) return;
  closeSettings();
  const currentTitle =
    (state.activeConversation && state.activeConversation.title) ||
    el.chatTitle.textContent ||
    '';
  el.renameChatInput.value = currentTitle === t('topbar.newChat') ? '' : currentTitle;
  if (el.renameChatError) {
    el.renameChatError.hidden = true;
    el.renameChatError.textContent = '';
  }
  el.renameChatModal.hidden = false;
  requestAnimationFrame(() => {
    el.renameChatInput.focus();
    el.renameChatInput.select();
  });
}

function closeRenameChatModal() {
  if (!el.renameChatModal) return;
  el.renameChatModal.hidden = true;
}

async function submitRenameChat(e) {
  if (e) e.preventDefault();
  const convId = state.activeConversationId;
  if (!convId || !el.renameChatInput) return;
  const nextTitle = el.renameChatInput.value.trim();

  if (el.renameChatSubmitBtn) el.renameChatSubmitBtn.disabled = true;
  if (el.renameChatError) {
    el.renameChatError.hidden = true;
    el.renameChatError.textContent = '';
  }

  try {
    const data = await fetchJson(`/api/conversations/${encodeURIComponent(convId)}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ title: nextTitle }),
    });
    const resolvedTitle = (data && typeof data.title === 'string' && data.title.trim()) || nextTitle || t('topbar.chat');
    if (state.activeConversation && state.activeConversation.id === convId) {
      state.activeConversation.title = resolvedTitle;
    }
    el.chatTitle.textContent = resolvedTitle;
    for (const c of state.conversations) {
      if (c.id === convId) {
        c.title = resolvedTitle;
      }
    }
    renderConversationList();
    closeRenameChatModal();
    showToast(data?.custom ? t('rename.updatedToast') : t('rename.resetToast'));
  } catch (err) {
    if (el.renameChatError) {
      el.renameChatError.textContent = err.message || t('rename.failed');
      el.renameChatError.hidden = false;
    }
  } finally {
    if (el.renameChatSubmitBtn) el.renameChatSubmitBtn.disabled = false;
  }
}

function updateRightPanelBadges() {
  const mediaTotal = state.artifactsCount + state.projectMediaItems.length;
  const gitTotal = state.gitChangedCount;
  const combined = gitTotal + mediaTotal;

  if (mediaTotal > 0) {
    el.tabMediaBadge.textContent = mediaTotal > 99 ? '99+' : String(mediaTotal);
    el.tabMediaBadge.hidden = false;
  } else {
    el.tabMediaBadge.hidden = true;
  }

  if (gitTotal > 0) {
    el.tabGitBadge.textContent = gitTotal > 99 ? '99+' : String(gitTotal);
    el.tabGitBadge.hidden = false;
  } else {
    el.tabGitBadge.hidden = true;
  }

  if (combined > 0) {
    el.rightPanelBadge.textContent = combined > 99 ? '99+' : String(combined);
    el.rightPanelBadge.hidden = false;
  } else {
    el.rightPanelBadge.hidden = true;
  }
}

function updateArtifactsBadge(count) {
  state.artifactsCount = Math.max(0, Number(count) || 0);
  updateRightPanelBadges();
}

function extractLocalVideoMedia(content, existingMedia = []) {
  if (!content || typeof content !== 'string') return [];
  const regex = /(?:file:\/\/)?(\/(?:Users|home)\/[^\s"'`<>()[\]]+\.(?:mp4|mov|m4v|webm))/gi;
  const existingUrls = new Set(
    (Array.isArray(existingMedia) ? existingMedia : []).map((m) => String(m.url || ''))
  );
  const seenPaths = new Set();
  const found = [];
  let match;
  while ((match = regex.exec(content)) !== null) {
    const rawPath = match[1].replace(/[.,;:!?]+$/, '');
    const absPath = extractLocalAllowedPath(rawPath);
    if (!absPath || seenPaths.has(absPath)) continue;
    seenPaths.add(absPath);
    const url = `/api/media?path=${encodeURIComponent(absPath)}`;
    if (existingUrls.has(url)) continue;
    const ext = absPath.split('.').pop().toLowerCase();
    const mimeType =
      ext === 'mov'
        ? 'video/quicktime'
        : ext === 'webm'
          ? 'video/webm'
          : 'video/mp4';
    found.push({
      name: basename(absPath) || 'Video',
      url,
      mimeType,
      localPath: absPath,
    });
  }
  return found;
}

function createMediaGridHtml(mediaItems) {
  if (!Array.isArray(mediaItems) || mediaItems.length === 0) return '';
  const cards = mediaItems
    .map((m) => {
      const rawSafeUrl = sanitizeUrl(m.url);
      const url = escapeHtml(rawSafeUrl);
      const mediaPath = extractPathFromApiMediaUrl(rawSafeUrl) || m.localPath || m.name || '';
      const name = escapeHtml(m.name || basename(mediaPath || m.url) || t('common.mediaCap'));
      const mime = String(m.mimeType || '').toLowerCase();
      const inferredKind = classifyLocalMediaKind(mediaPath);
      if (mime.startsWith('video/') || m.kind === 'video' || (!mime && inferredKind === 'video')) {
        const sizeLabel = m.size ? ` • ${formatBytes(m.size)}` : '';
        return (
          `<div class="media-card">` +
            `<video controls playsinline preload="metadata" src="${url}"></video>` +
            `<div class="media-card-footer">` +
              `<div class="media-caption" title="${name}">${name}${escapeHtml(sizeLabel)}</div>` +
              `<div class="media-card-actions">` +
                `<button type="button" class="media-action-btn" data-video-src="${url}" data-video-title="${name}">${escapeHtml(t('common.expand'))}</button>` +
                `<a class="media-download-link" href="${url}" download="${name}" data-media-download="true" data-download-name="${name}">${escapeHtml(t('common.download'))}</a>` +
              `</div>` +
            `</div>` +
          `</div>`
        );
      }
      if (mime.startsWith('image/') || m.kind === 'image' || (!mime && inferredKind === 'image')) {
        const sizeLabel = m.size ? ` • ${formatBytes(m.size)}` : '';
        return (
          `<div class="media-card">` +
            `<img src="${url}" alt="${name}" loading="lazy" data-lightbox-src="${url}" data-lightbox-title="${name}">` +
            `<div class="media-caption">${name}${escapeHtml(sizeLabel)}</div>` +
          `</div>`
        );
      }
      if (rawSafeUrl === '#') {
        return (
          `<div class="artifact-file-item">` +
            `<span class="artifact-file-info"><span class="artifact-file-name">${name}</span></span>` +
          `</div>`
        );
      }
      if (rawSafeUrl.startsWith('/api/media')) {
        const localPathAttr = mediaPath ? ` data-local-path="${escapeHtml(mediaPath)}"` : '';
        return (
          `<a class="artifact-file-item" href="${url}" data-local-kind="doc" data-media-url="${url}"${localPathAttr} data-media-title="${name}">` +
            `<span class="artifact-file-info"><span class="artifact-file-name">${name}</span></span>` +
            `<span class="artifact-kind-tag">${escapeHtml(t('common.preview'))}</span>` +
          `</a>`
        );
      }
      return (
        `<a class="artifact-file-item" href="${url}" target="_blank" rel="noopener noreferrer">` +
          `<span class="artifact-file-info"><span class="artifact-file-name">${name}</span></span>` +
          `<span class="artifact-kind-tag">${escapeHtml(t('common.open'))}</span>` +
        `</a>`
      );
    })
    .join('');
  return `<div class="media-grid">${cards}</div>`;
}

function createThinkingAccordionHtml(thinking, toolCalls) {
  const hasThinking = Boolean(thinking && thinking.trim());
  const tools = Array.isArray(toolCalls) ? toolCalls : [];
  if (!hasThinking && tools.length === 0) return '';

  const parts = [];
  if (hasThinking) parts.push(t('chat.thinking'));
  if (tools.length > 0) parts.push(t('chat.toolCount', { count: tools.length }));
  const summaryLabel = parts.join(' • ');

  const toolPillsHtml = tools.length
    ? `<div class="tool-pills">${tools
        .map((tItem) => {
          const name = typeof tItem === 'string' ? tItem : tItem.name || t('chat.toolSingle');
          const args = typeof tItem === 'object' && tItem.argsSummary ? ` ${tItem.argsSummary}` : '';
          return `<span class="tool-pill" title="${escapeHtml(name + args)}">${escapeHtml(name)}${args ? `: ${escapeHtml(args)}` : ''}</span>`;
        })
        .join('')}</div>`
    : '';

  const thinkingHtml = hasThinking
    ? `<p class="thinking-text">${escapeHtml(thinking.trim())}</p>`
    : '';

  return (
    `<details class="thinking-box">` +
      `<summary class="thinking-summary">` +
        `<span class="thinking-summary-left">` +
          `<svg class="thinking-chevron" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 6l6 6-6 6"/></svg>` +
          `<span>${escapeHtml(t('chat.thinkingTools'))}</span>` +
        `</span>` +
        `<span>${escapeHtml(summaryLabel)}</span>` +
      `</summary>` +
      `<div class="thinking-body">${toolPillsHtml}${thinkingHtml}</div>` +
    `</details>`
  );
}

function formatMessageTimestamp(value) {
  const ms = toTimestampMs(value);
  if (!ms) return '';
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n) => String(n).padStart(2, '0');
  return `${pad(d.getDate())}.${pad(d.getMonth() + 1)}.${d.getFullYear()} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

const MSG_COPY_ICON_SVG =
  '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
  '<rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect>' +
  '<path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>' +
  '</svg>';

const MSG_REUSE_ICON_SVG =
  '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
  '<path d="M12 20h9"></path>' +
  '<path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"></path>' +
  '</svg>';

function renderMessageFooter(wrapper, { createdAt = '', role = 'assistant', rawText = '' } = {}) {
  if (!wrapper) return;
  const formatted = formatMessageTimestamp(createdAt);
  const textToCopy = String(rawText || '').trim();
  if (!formatted && !textToCopy) return;

  let footer = wrapper.querySelector('.msg-footer');
  if (!footer) {
    footer = document.createElement('div');
    footer.className = `msg-footer ${role === 'user' ? 'msg-footer-user' : 'msg-footer-assistant'}`;
    wrapper.appendChild(footer);
  }
  footer.innerHTML = '';

  const actions = document.createElement('div');
  actions.className = 'msg-actions';

  if (textToCopy) {
    const copyBtn = document.createElement('button');
    copyBtn.type = 'button';
    copyBtn.className = 'msg-action-btn';
    copyBtn.title = t('chat.copyMsgAria');
    copyBtn.setAttribute('aria-label', t('chat.copyMsgAria'));
    copyBtn.innerHTML = `${MSG_COPY_ICON_SVG}<span>${escapeHtml(t('common.copy'))}</span>`;
    copyBtn.addEventListener('click', async () => {
      const ok = await copyTextReliable(textToCopy);
      if (ok) {
        copyBtn.classList.add('is-copied');
        copyBtn.innerHTML = `<span>✓ ${escapeHtml(t('common.copied'))}</span>`;
        setTimeout(() => {
          copyBtn.classList.remove('is-copied');
          copyBtn.innerHTML = `${MSG_COPY_ICON_SVG}<span>${escapeHtml(t('common.copy'))}</span>`;
        }, 1600);
      } else {
        showToast(t('common.copyFailed'));
      }
    });
    actions.appendChild(copyBtn);

    if (role === 'user') {
      const reuseBtn = document.createElement('button');
      reuseBtn.type = 'button';
      reuseBtn.className = 'msg-action-btn';
      reuseBtn.title = t('chat.reuseMsgAria');
      reuseBtn.setAttribute('aria-label', t('chat.reuseMsgAria'));
      reuseBtn.innerHTML = `${MSG_REUSE_ICON_SVG}<span>${escapeHtml(t('chat.reuseLabel'))}</span>`;
      reuseBtn.addEventListener('click', () => {
        el.promptInput.value = textToCopy;
        autoResizeInput();
        updateSendButtonState();
        el.promptInput.focus();
      });
      actions.appendChild(reuseBtn);
    }
  }

  const tsEl = formatted ? document.createElement('span') : null;
  if (tsEl) {
    tsEl.className = 'msg-timestamp';
    tsEl.textContent = formatted;
  }

  if (role === 'user') {
    if (actions.childElementCount > 0) footer.appendChild(actions);
    if (tsEl) footer.appendChild(tsEl);
  } else {
    if (tsEl) footer.appendChild(tsEl);
    if (actions.childElementCount > 0) footer.appendChild(actions);
  }
}

function createErrorBannerWithRetry(message, retryItem, { userEl = null, assistantEl = null } = {}) {
  const errDiv = document.createElement('div');
  errDiv.className = 'error-banner';

  const textEl = document.createElement('div');
  textEl.className = 'error-banner-text';
  textEl.textContent = message || t('common.errorGeneric');
  errDiv.appendChild(textEl);

  if (retryItem && (retryItem.prompt || (Array.isArray(retryItem.attachments) && retryItem.attachments.length > 0))) {
    const retryBtn = document.createElement('button');
    retryBtn.type = 'button';
    retryBtn.className = 'retry-msg-btn';
    retryBtn.textContent = t('chat.retryBtn');
    retryBtn.addEventListener('click', () => {
      if (state.isStreaming) {
        showToast(t('chat.waitActiveResponse'));
        return;
      }
      if (userEl && userEl.parentNode) userEl.remove();
      if (assistantEl && assistantEl.parentNode) assistantEl.remove();
      sendMessagePayload(retryItem);
    });
    errDiv.appendChild(retryBtn);
  }

  return errDiv;
}

function createMessageElement(msg) {
  const wrapper = document.createElement('article');
  const isUser = msg.role === 'user';
  wrapper.className = `msg ${isUser ? 'msg-user' : 'msg-assistant'}`;

  if (isUser) {
    const bubble = document.createElement('div');
    bubble.className = 'msg-bubble';

    if (Array.isArray(msg.media) && msg.media.length > 0) {
      const attWrap = document.createElement('div');
      attWrap.className = 'msg-user-attachments';
      const isImageMedia = (m) => {
        const mime = String(m.mimeType || '').toLowerCase();
        if (mime.startsWith('image/')) return true;
        if (mime) return false;
        const p = extractPathFromApiMediaUrl(m.url) || m.name || m.url || '';
        return classifyLocalMediaKind(p) === 'image';
      };
      const imgItems = msg.media.filter(isImageMedia);
      const fileItems = msg.media.filter((m) => !isImageMedia(m));

      if (imgItems.length > 0) {
        const grid = document.createElement('div');
        grid.className = 'msg-user-img-grid';
        for (const m of imgItems) {
          const safeUrl = sanitizeUrl(m.url);
          if (safeUrl === '#') continue;
          const safeName =
            m.name || basename(extractPathFromApiMediaUrl(safeUrl) || safeUrl) || t('common.image');
          const img = document.createElement('img');
          img.className = 'msg-user-img-thumb';
          img.src = safeUrl;
          img.alt = safeName;
          img.loading = 'lazy';
          img.dataset.lightboxSrc = safeUrl;
          img.dataset.lightboxTitle = safeName;
          grid.appendChild(img);
        }
        if (grid.childElementCount > 0) {
          attWrap.appendChild(grid);
        }
      }

      for (const m of fileItems) {
        const safeUrl = sanitizeUrl(m.url);
        const mediaPath = extractPathFromApiMediaUrl(safeUrl);
        const safeName = m.name || basename(mediaPath || safeUrl) || t('common.file');
        if (safeUrl === '#') {
          const chip = document.createElement('span');
          chip.className = 'msg-user-file-chip';
          chip.innerHTML = `<span>📎</span><span>${escapeHtml(safeName)}</span>`;
          attWrap.appendChild(chip);
          continue;
        }
        const link = document.createElement('a');
        link.className = 'msg-user-file-chip';
        link.href = safeUrl;
        if (safeUrl.startsWith('/api/media')) {
          const mime = String(m.mimeType || '').toLowerCase();
          const kind = mime.startsWith('video/')
            ? 'video'
            : classifyLocalMediaKind(mediaPath || safeName);
          link.dataset.localKind = kind;
          link.dataset.mediaUrl = safeUrl;
          link.dataset.mediaTitle = safeName;
          if (mediaPath) link.dataset.localPath = mediaPath;
        } else {
          link.target = '_blank';
          link.rel = 'noopener noreferrer';
        }
        link.innerHTML = `<span>📎</span><span>${escapeHtml(safeName)}</span>`;
        attWrap.appendChild(link);
      }

      bubble.appendChild(attWrap);
    }

    if (msg.content) {
      const textDiv = document.createElement('div');
      textDiv.className = 'msg-user-text';
      textDiv.textContent = msg.content;
      bubble.appendChild(textDiv);
    }

    wrapper.appendChild(bubble);
    renderMessageFooter(wrapper, { createdAt: msg.createdAt, role: 'user', rawText: msg.content || '' });
    return wrapper;
  }

  const header = document.createElement('div');
  header.className = 'msg-assistant-header';
  header.innerHTML = `<img src="/icon.svg" alt="" class="assistant-avatar" width="20" height="20"><span>ZeroG</span>`;
  wrapper.appendChild(header);

  const thinkingContainer = document.createElement('div');
  thinkingContainer.className = 'msg-thinking-slot';
  thinkingContainer.style.width = '100%';
  thinkingContainer.innerHTML = createThinkingAccordionHtml(msg.thinking, msg.toolCalls);
  wrapper.appendChild(thinkingContainer);

  const body = document.createElement('div');
  body.className = 'msg-assistant-body markdown-body';
  body.innerHTML = msg.content ? renderMarkdown(msg.content) : '';
  wrapper.appendChild(body);

  const inlineMedia = [
    ...(Array.isArray(msg.media) ? msg.media : []),
    ...extractLocalVideoMedia(msg.content || '', msg.media || []),
  ];
  if (inlineMedia.length > 0) {
    const mediaSlot = document.createElement('div');
    mediaSlot.className = 'msg-media-slot';
    mediaSlot.style.width = '100%';
    mediaSlot.innerHTML = createMediaGridHtml(inlineMedia);
    wrapper.appendChild(mediaSlot);
  }

  renderMessageFooter(wrapper, { createdAt: msg.createdAt, role: 'assistant', rawText: msg.content || '' });
  return wrapper;
}

function createLoadOlderElement() {
  const wrap = document.createElement('div');
  wrap.className = 'load-older-wrap';
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'load-older-btn';
  btn.textContent = t('chat.loadOlder');
  wrap.appendChild(btn);
  return wrap;
}

function buildMessagesFragment(messages) {
  const frag = document.createDocumentFragment();
  for (const msg of messages) {
    const hasContent = Boolean(msg.content && msg.content.trim());
    const hasThinking = Boolean(msg.thinking && msg.thinking.trim());
    const hasTools = Array.isArray(msg.toolCalls) && msg.toolCalls.length > 0;
    const hasMedia = Array.isArray(msg.media) && msg.media.length > 0;
    if (!hasContent && !hasThinking && !hasTools && !hasMedia) continue;
    frag.appendChild(createMessageElement(msg));
  }
  return frag;
}

function renderMessages(messages, { hasMore = false } = {}) {
  codeBlockStore = [];
  liveCodeBlockStore = [];
  if (!messages || messages.length === 0) {
    el.emptyState.hidden = false;
    el.messageList.hidden = true;
    el.messageList.innerHTML = '';
    updateHandoffButtonsVisibility();
    return;
  }

  el.emptyState.hidden = true;
  el.messageList.hidden = false;

  const frag = document.createDocumentFragment();
  if (hasMore) {
    frag.appendChild(createLoadOlderElement());
  }
  frag.appendChild(buildMessagesFragment(messages));

  el.messageList.innerHTML = '';
  el.messageList.appendChild(frag);
  updateHandoffButtonsVisibility();
}

function collectConversationArtifacts(conv) {
  const seen = new Set();
  const items = [];

  const pushItem = (item) => {
    const key = item.url || item.path || item.name;
    if (!key || seen.has(key)) return;
    seen.add(key);
    items.push(item);
  };

  for (const art of conv?.artifacts || []) {
    pushItem(art);
  }

  for (const msg of conv?.messages || []) {
    for (const m of msg.media || []) {
      const mime = String(m.mimeType || '').toLowerCase();
      const kind = mime.startsWith('video/')
        ? 'video'
        : mime.startsWith('image/')
          ? 'image'
          : 'file';
      pushItem({
        name: m.name || basename(m.url) || 'Medya',
        url: m.url,
        mimeType: m.mimeType || '',
        size: m.size,
        kind,
      });
    }
  }

  return items;
}

function renderArtifactsSheet(conv) {
  const items = collectConversationArtifacts(conv);
  updateArtifactsBadge(items.length);
  el.chatArtifactsCount.textContent = String(items.length);

  if (items.length === 0) {
    el.artifactsContent.innerHTML = `<div class="empty-artifacts-sm">${escapeHtml(t('media.chatArtifactsEmpty'))}</div>`;
    updateMediaSummaryText();
    return;
  }

  const videos = items.filter((i) => i.kind === 'video' || String(i.mimeType).startsWith('video/'));
  const images = items.filter((i) => i.kind === 'image' || String(i.mimeType).startsWith('image/'));
  const docs = items.filter((i) => !videos.includes(i) && !images.includes(i));

  const sections = [];

  if (videos.length > 0) {
    sections.push(
      `<div>` +
        `<h4 class="artifact-section-title">${escapeHtml(t('media.videosSection', { count: videos.length }))}</h4>` +
        `<div class="media-grid">${videos
          .map((v) => {
            const safeUrl = escapeHtml(sanitizeUrl(v.url));
            const safeName = escapeHtml(v.name || t('common.video'));
            const sizeLabel = v.size ? ` • ${formatBytes(v.size)}` : '';
            return (
              `<div class="media-card">` +
                `<video controls playsinline preload="metadata" src="${safeUrl}"></video>` +
                `<div class="media-card-footer">` +
                  `<div class="media-caption" title="${safeName}">${safeName}${escapeHtml(sizeLabel)}</div>` +
                  `<div class="media-card-actions">` +
                    `<button type="button" class="media-action-btn" data-video-src="${safeUrl}" data-video-title="${safeName}">${escapeHtml(t('common.expand'))}</button>` +
                    `<a class="media-download-link" href="${safeUrl}" download="${safeName}" data-media-download="true" data-download-name="${safeName}">${escapeHtml(t('common.download'))}</a>` +
                  `</div>` +
                `</div>` +
              `</div>`
            );
          })
          .join('')}</div>` +
      `</div>`
    );
  }

  if (images.length > 0) {
    sections.push(
      `<div>` +
        `<h4 class="artifact-section-title">${escapeHtml(t('media.imagesSection', { count: images.length }))}</h4>` +
        `<div class="media-grid">${images
          .map((img) => {
            const safeUrl = escapeHtml(sanitizeUrl(img.url));
            const safeName = escapeHtml(img.name || t('common.image'));
            return (
              `<div class="media-card">` +
                `<img src="${safeUrl}" alt="${safeName}" loading="lazy" data-lightbox-src="${safeUrl}" data-lightbox-title="${safeName}">` +
                `<div class="media-caption">${safeName}${img.size ? ` • ${formatBytes(img.size)}` : ''}</div>` +
              `</div>`
            );
          })
          .join('')}</div>` +
      `</div>`
    );
  }

  if (docs.length > 0) {
    sections.push(
      `<div>` +
        `<h4 class="artifact-section-title">${escapeHtml(t('media.docsSection', { count: docs.length }))}</h4>` +
        `<div class="artifact-file-list">${docs
          .map((doc) => {
            const rawSafeUrl = sanitizeUrl(doc.url);
            const safeUrl = escapeHtml(rawSafeUrl);
            const safeName = escapeHtml(doc.name || t('common.file'));
            const meta = [doc.kind?.toUpperCase(), formatBytes(doc.size)].filter(Boolean).join(' • ');
            if (rawSafeUrl === '#') {
              return (
                `<div class="artifact-file-item">` +
                  `<span class="artifact-file-info">` +
                    `<span class="artifact-file-name">${safeName}</span>` +
                    (meta ? `<span class="artifact-file-meta">${escapeHtml(meta)}</span>` : '') +
                  `</span>` +
                `</div>`
              );
            }
            if (doc.kind === 'markdown' || rawSafeUrl.startsWith('/api/media')) {
              const mediaPath = extractPathFromApiMediaUrl(rawSafeUrl);
              const localPathAttr = mediaPath ? ` data-local-path="${escapeHtml(mediaPath)}"` : '';
              return (
                `<button type="button" class="artifact-file-item" data-local-kind="doc" data-media-url="${safeUrl}"${localPathAttr} data-media-title="${safeName}">` +
                  `<span class="artifact-file-info">` +
                    `<span class="artifact-file-name">${safeName}</span>` +
                    (meta ? `<span class="artifact-file-meta">${escapeHtml(meta)}</span>` : '') +
                  `</span>` +
                  `<span class="artifact-kind-tag">${escapeHtml(t('common.preview'))}</span>` +
                `</button>`
              );
            }
            return (
              `<a class="artifact-file-item" href="${safeUrl}" target="_blank" rel="noopener noreferrer">` +
                `<span class="artifact-file-info">` +
                  `<span class="artifact-file-name">${safeName}</span>` +
                  (meta ? `<span class="artifact-file-meta">${escapeHtml(meta)}</span>` : '') +
                `</span>` +
                `<span class="artifact-kind-tag">${escapeHtml(t('common.open'))}</span>` +
              `</a>`
            );
          })
          .join('')}</div>` +
      `</div>`
    );
  }

  el.artifactsContent.innerHTML = sections.join('');
  updateMediaSummaryText();
}

/* ---------------- Chat & Detached Background Job Polling ---------------- */

function detachActiveJobPolling() {
  state.activeJobPollToken += 1;
  if (state.activeJobPollTimer) {
    clearTimeout(state.activeJobPollTimer);
    state.activeJobPollTimer = null;
  }
  state.activeJobId = null;
  state.activeJobConversationId = null;
  state.activeJobAssistantEl = null;
  state.activeJobConsecutiveErrors = 0;
  state.activeJobSnapshotSig = '';
  state.activeJobPollNow = null;
  setStreamingUI(false);
}

function startNewChat() {
  if (state.activeJobId || state.isStreaming) {
    // Detach UI polling without killing the server-side background job
    detachActiveJobPolling();
  }
  stopConversationWatch();
  closeSlashMenu();
  closeModelPicker();
  state.activeConversationId = null;
  state.activeConversation = null;
  state.lastRenderedConvSig = '';
  state.backgroundScrollAnchor = null;
  cancelMediaBottomPin();
  state.messageQueue = [];
  renderQueueBar();
  state.hasMoreMessages = false;
  state.oldestStepIndex = -1;
  state.totalMessages = 0;
  state.isLoadingOlder = false;
  history.replaceState(null, '', location.pathname);
  updateTopbarForConversation(null);
  renderActiveConfigPills();
  renderConversationList();
  renderArtifactsSheet(null);
  syncRightPanelForWorkspace();
  el.messageList.innerHTML = '';
  el.messageList.hidden = true;
  el.emptyState.hidden = false;
  el.scrollBottomBtn.hidden = true;
  closeDrawer();
  el.promptInput.focus();
}

function startNewChatInProject(projectPath, projectName) {
  const normalized = normalizeWorkspacePath(projectPath || '');
  state.panelWorkspaceOverride = '';
  state.selectedWorkspace = normalized;
  localStorage.setItem(STORAGE_KEYS.workspace, state.selectedWorkspace);

  if (normalized && !state.workspaces.some((w) => normalizeWorkspacePath(w.path) === normalized)) {
    state.workspaces.push({ name: projectName || basename(normalized), path: normalized });
    renderWorkspaceSelect();
  } else {
    el.workspaceSelect.value = state.selectedWorkspace;
  }

  startNewChat();
  showToast(
    normalized
      ? t('chat.newChatInProjectToast', { name: projectName || basename(normalized) })
      : t('chat.newChatToast')
  );
}

function setStreamingUI(streaming) {
  state.isStreaming = streaming;
  el.stopBtn.hidden = !streaming;
  el.sendBtn.hidden = false;
  el.sendBtn.classList.toggle('is-queue-mode', streaming);
  const label = streaming ? t('composer.queueSend') : t('common.send');
  el.sendBtn.title = label;
  el.sendBtn.setAttribute('aria-label', label);
  if (!streaming) {
    el.liveToolBanner.hidden = true;
  }
  updateSendButtonState();
}

function updateSendButtonState() {
  const hasText = el.promptInput.value.trim().length > 0;
  const hasReadyAttachments = state.pendingAttachments.some((a) => !a.uploading && a.path);
  const hasUploading = state.pendingAttachments.some((a) => a.uploading);
  el.sendBtn.disabled = (!hasText && !hasReadyAttachments) || hasUploading;
}

function autoResizeInput() {
  el.promptInput.style.height = 'auto';
  const next = Math.min(el.promptInput.scrollHeight, 150);
  el.promptInput.style.height = `${next}px`;
}

function mapJobToolsForAccordion(tools) {
  if (!Array.isArray(tools)) return [];
  return tools.map((t) => {
    if (typeof t === 'string') return { name: t, argsSummary: '' };
    return {
      name: t?.name || i18n.t('chat.toolSingle'),
      argsSummary: t?.status || t?.argsSummary || '',
    };
  });
}

function localizePermissionOptionLabel(opt) {
  const kind = String(opt?.kind || '').toLowerCase();
  const rawName = String(opt?.name || '').trim();
  if (kind === 'allow_once') return t('perm.allowOnce');
  if (kind === 'allow_always') return t('perm.allowAlways');
  if (kind === 'reject_once') return t('perm.rejectOnce');
  if (kind === 'reject_always') return t('perm.rejectAlways');
  return rawName || kind || t('common.select');
}

function getPermissionButtonClass(kind) {
  const k = String(kind || '').toLowerCase();
  if (k === 'allow_once') return 'perm-btn perm-btn-allow';
  if (k === 'allow_always') return 'perm-btn perm-btn-always';
  if (k === 'reject_once' || k === 'reject_always') return 'perm-btn perm-btn-reject';
  return 'perm-btn';
}

function renderPendingPermissionCard(assistantEl, job) {
  if (!assistantEl) return false;
  const existing = assistantEl.querySelector('.permission-card');
  const perm = job?.status === 'running' ? job.pendingPermission : null;

  if (!perm || !perm.requestId) {
    if (existing) existing.remove();
    return false;
  }

  if (existing && existing.dataset.requestId === perm.requestId) {
    return false;
  }
  if (existing) existing.remove();

  const card = document.createElement('div');
  card.className = 'permission-card';
  card.dataset.requestId = perm.requestId;
  card.dataset.jobId = job.jobId || state.activeJobId || '';

  const options = Array.isArray(perm.options) ? perm.options : [];
  const cmdHtml = perm.command
    ? `<pre class="perm-command"><code>${escapeHtml(perm.command)}</code></pre>`
    : '';
  const detailHtml = perm.detail
    ? `<div class="perm-detail">${escapeHtml(perm.detail)}</div>`
    : '';
  const buttonsHtml =
    options.length > 0
      ? options
          .map(
            (opt) =>
              `<button type="button" class="${getPermissionButtonClass(opt.kind)}" ` +
              `data-perm-job="${escapeHtml(job.jobId || state.activeJobId || '')}" ` +
              `data-perm-req="${escapeHtml(perm.requestId)}" ` +
              `data-perm-opt="${escapeHtml(opt.optionId)}">` +
              `${escapeHtml(localizePermissionOptionLabel(opt))}` +
              `</button>`
          )
          .join('')
      : `<button type="button" class="perm-btn perm-btn-reject" data-perm-job="${escapeHtml(job.jobId || state.activeJobId || '')}" data-perm-req="${escapeHtml(perm.requestId)}" data-perm-opt="">${escapeHtml(t('perm.cancelAction'))}</button>`;

  card.innerHTML =
    `<div class="perm-header">` +
      `<span class="perm-badge">${escapeHtml(t('perm.badge'))}</span>` +
      `<span class="perm-title">${escapeHtml(perm.title || t('perm.defaultTitle'))}</span>` +
    `</div>` +
    cmdHtml +
    detailHtml +
    `<div class="perm-actions">${buttonsHtml}</div>`;

  assistantEl.appendChild(card);
  return true;
}

async function submitPermissionDecision(jobId, requestId, optionId, cardEl) {
  if (!jobId) return;
  const buttons = cardEl ? Array.from(cardEl.querySelectorAll('button')) : [];
  for (const btn of buttons) {
    btn.disabled = true;
  }
  try {
    await fetchJson(`/api/chat/job/${encodeURIComponent(jobId)}/permission`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ requestId, optionId }),
    });
    if (cardEl && cardEl.isConnected) {
      cardEl.remove();
    }
    showToast(optionId ? t('perm.approvedToast') : t('perm.rejectedToast'));
    state.activeJobPollNow?.();
  } catch (err) {
    for (const btn of buttons) {
      btn.disabled = false;
    }
    showToast(t('perm.sendFailed', { message: err.message }));
  }
}

function renderLiveJobUpdate(assistantEl, job, { force = false } = {}) {
  if (!assistantEl || !assistantEl.isConnected || !job) return;

  const text = typeof job.text === 'string' ? job.text : '';
  const thinking = typeof job.thinking === 'string' ? job.thinking : '';
  const tools = mapJobToolsForAccordion(job.tools);
  const activeTool = typeof job.activeTool === 'string' ? job.activeTool : '';
  const permId = job.pendingPermission?.requestId || '';
  const sig = `${job.status || ''}|${text.length}|${thinking.length}|${tools.length}|${activeTool}|${permId}|${job.updatedAt || ''}`;

  if (!force && sig === state.activeJobSnapshotSig) {
    return;
  }
  state.activeJobSnapshotSig = sig;

  const shouldStick = isNearBottom(180);
  const thinkingSlot = assistantEl.querySelector('.msg-thinking-slot');
  const bodyEl = assistantEl.querySelector('.msg-assistant-body');

  if (thinkingSlot && (thinking || tools.length > 0)) {
    const wasOpen = Boolean(thinkingSlot.querySelector('details.thinking-box')?.open);
    thinkingSlot.innerHTML = createThinkingAccordionHtml(thinking, tools);
    if (wasOpen) {
      const details = thinkingSlot.querySelector('details.thinking-box');
      if (details) details.open = true;
    }
  }

  if (bodyEl) {
    if (text) {
      bodyEl.innerHTML = renderMarkdown(text, { liveStream: true });
    } else if (job.status === 'running') {
      liveCodeBlockStore = [];
      bodyEl.innerHTML = '<div class="streaming-dots"><span></span><span></span><span></span></div>';
    }
  }

  const permAdded = renderPendingPermissionCard(assistantEl, job);

  if (job.status === 'running') {
    if (permId) {
      el.liveToolText.textContent = t('chat.liveWaitingPerm', {
        title: job.pendingPermission.title || t('perm.shortTitle'),
      });
      el.liveToolBanner.hidden = false;
    } else if (activeTool) {
      el.liveToolText.textContent = t('chat.liveRunningTool', { tool: activeTool });
      el.liveToolBanner.hidden = false;
    } else if (thinking && !text) {
      el.liveToolText.textContent = t('chat.liveThinking');
      el.liveToolBanner.hidden = false;
    } else {
      el.liveToolBanner.hidden = true;
    }
  }

  if (shouldStick || permAdded) {
    scrollToBottom(true);
  }
}

function finalizeJob(assistantEl, job, viewConvId) {
  const jobId = job?.jobId || state.activeJobId || '';
  const resolvedConvId =
    viewConvId ||
    state.activeConversationId ||
    job?.desktopSourceId ||
    job?.conversationId ||
    '';

  detachActiveJobPolling();
  clearActiveJobSession(jobId);

  if (!state.activeConversationId && resolvedConvId) {
    state.activeConversationId = resolvedConvId;
    history.replaceState(null, '', `#c=${encodeURIComponent(resolvedConvId)}`);
  }

  if (assistantEl && assistantEl.isConnected && job) {
    assistantEl.querySelector('.permission-card')?.remove();
    const thinkingSlot = assistantEl.querySelector('.msg-thinking-slot');
    const bodyEl = assistantEl.querySelector('.msg-assistant-body');
    const text = typeof job.text === 'string' ? job.text : '';
    const thinking = typeof job.thinking === 'string' ? job.thinking : '';
    const tools = mapJobToolsForAccordion(job.tools);

    if (thinkingSlot && (thinking || tools.length > 0)) {
      const wasOpen = Boolean(thinkingSlot.querySelector('details.thinking-box')?.open);
      thinkingSlot.innerHTML = createThinkingAccordionHtml(thinking, tools);
      if (wasOpen) {
        const details = thinkingSlot.querySelector('details.thinking-box');
        if (details) details.open = true;
      }
    }

    if (bodyEl) {
      liveCodeBlockStore = [];
      if (text) {
        bodyEl.innerHTML = renderMarkdown(text);
        const localVideos = extractLocalVideoMedia(text);
        if (localVideos.length > 0 && !assistantEl.querySelector('.msg-media-slot')) {
          const mediaSlot = document.createElement('div');
          mediaSlot.className = 'msg-media-slot';
          mediaSlot.style.width = '100%';
          mediaSlot.innerHTML = createMediaGridHtml(localVideos);
          assistantEl.appendChild(mediaSlot);
        }
      } else if (job.status === 'done') {
        bodyEl.innerHTML = `<p style="color:var(--text-muted)">${escapeHtml(t('chat.responseDone'))}</p>`;
      } else if (job.status === 'stopped') {
        bodyEl.innerHTML = `<p style="color:var(--text-muted)">${escapeHtml(t('chat.stopped'))}</p>`;
      } else if (job.status === 'error') {
        bodyEl.innerHTML = '';
      }
    }

    if (job.status === 'stopped' && text && !assistantEl.querySelector('.job-stopped-note')) {
      const note = document.createElement('div');
      note.className = 'job-stopped-note';
      note.textContent = t('chat.responseStopped');
      assistantEl.appendChild(note);
    }

    if (job.status === 'error' && !assistantEl.querySelector('.error-banner')) {
      const retryItem =
        state.activeJobRetryItem ||
        (state.lastSentItem &&
        (!state.lastSentItemConvId || state.lastSentItemConvId === (state.activeConversationId || resolvedConvId))
          ? state.lastSentItem
          : null);
      const errDiv = createErrorBannerWithRetry(job.error || t('common.errorGeneric'), retryItem, {
        userEl: state.activeJobUserEl || null,
        assistantEl,
      });
      assistantEl.appendChild(errDiv);
    }

    renderMessageFooter(assistantEl, {
      createdAt: job.updatedAt || new Date().toISOString(),
      role: 'assistant',
      rawText: text || '',
    });

    if (isNearBottom(180)) {
      scrollToBottom(true);
    }
  }

  loadConversations();
  refreshGitStatus();
  updateHandoffButtonsVisibility();

  const finalConvId = state.activeConversationId || resolvedConvId;
  const shouldAutoDispatchNext =
    job?.status === 'done' &&
    state.messageQueue.length > 0 &&
    !state.queueDispatchingNow &&
    (!finalConvId || finalConvId === state.activeConversationId);

  if (finalConvId && finalConvId === state.activeConversationId) {
    fetchJson(`/api/conversations/${encodeURIComponent(finalConvId)}?tail=${MESSAGE_PAGE_SIZE}`)
      .then((conv) => {
        if (state.activeConversationId !== finalConvId) return;
        state.activeConversation = conv;
        state.lastRenderedConvSig = computeConversationFingerprint(conv);
        updateTopbarForConversation(conv);
        renderArtifactsSheet(conv);
      })
      .catch(() => {});
    if (!shouldAutoDispatchNext) {
      startConversationWatch(finalConvId);
    }
  }

  if (shouldAutoDispatchNext) {
    const nextItem = state.messageQueue.shift();
    renderQueueBar();
    if (nextItem) {
      setTimeout(() => {
        if (!state.isStreaming && !state.queueDispatchingNow) {
          sendMessagePayload(nextItem);
        } else {
          state.messageQueue.unshift(nextItem);
          renderQueueBar();
        }
      }, 60);
    }
  }
}

function startJobPolling(jobId, { assistantEl, userEl = null, retryItem = null, viewConvId = null, initialDelayMs = 350 } = {}) {
  if (!jobId) return;

  const token = ++state.activeJobPollToken;
  if (state.activeJobPollTimer) {
    clearTimeout(state.activeJobPollTimer);
    state.activeJobPollTimer = null;
  }

  state.activeJobId = jobId;
  state.activeJobConversationId = viewConvId || state.activeConversationId || null;
  state.activeJobAssistantEl = assistantEl || null;
  state.activeJobUserEl = userEl || null;
  state.activeJobRetryItem = retryItem || null;
  state.activeJobConsecutiveErrors = 0;
  state.activeJobSnapshotSig = '';

  saveActiveJobSession(jobId, state.activeJobConversationId || '');
  stopConversationWatch();
  setStreamingUI(true);

  let inFlight = false;

  const scheduleNext = (delayMs) => {
    if (token !== state.activeJobPollToken) return;
    if (state.activeJobPollTimer) clearTimeout(state.activeJobPollTimer);
    state.activeJobPollTimer = setTimeout(pollOnce, delayMs);
  };

  const pollOnce = async () => {
    if (token !== state.activeJobPollToken || inFlight) return;
    inFlight = true;
    try {
      const res = await fetch(`/api/chat/job/${encodeURIComponent(jobId)}`, {
        method: 'GET',
        cache: 'no-store',
        headers: { Accept: 'application/json' },
      });

      if (token !== state.activeJobPollToken) return;

      if (res.status === 404) {
        // Job expired or server restarted
        const fallbackConvId = state.activeJobConversationId || viewConvId;
        detachActiveJobPolling();
        clearActiveJobSession(jobId);
        if (fallbackConvId && fallbackConvId === state.activeConversationId) {
          handleLiveConversationUpdate(fallbackConvId);
          startConversationWatch(fallbackConvId);
        }
        return;
      }

      if (!res.ok) {
        throw new Error(`HTTP ${res.status}`);
      }

      const job = await res.json();
      if (token !== state.activeJobPollToken) return;

      state.activeJobConsecutiveErrors = 0;

      const resolvedConvId = job.desktopSourceId || job.conversationId || '';
      if (!state.activeConversationId && resolvedConvId) {
        state.activeConversationId = resolvedConvId;
        state.activeJobConversationId = resolvedConvId;
        history.replaceState(null, '', `#c=${encodeURIComponent(resolvedConvId)}`);
        saveActiveJobSession(jobId, resolvedConvId);
      } else if (!state.activeJobConversationId && resolvedConvId) {
        state.activeJobConversationId = resolvedConvId;
        saveActiveJobSession(jobId, resolvedConvId);
      }

      if (job.status === 'running') {
        renderLiveJobUpdate(assistantEl, job);
        scheduleNext(JOB_POLL_INTERVAL_MS);
      } else {
        finalizeJob(assistantEl, job, state.activeJobConversationId || viewConvId);
      }
    } catch {
      if (token !== state.activeJobPollToken) return;
      // Transient network hiccup (e.g. phone locked, app backgrounded, Tailscale reconnect) — retry silently
      state.activeJobConsecutiveErrors += 1;
      if (state.activeJobConsecutiveErrors >= 3) {
        el.liveToolText.textContent = t('chat.reconnecting');
        el.liveToolBanner.hidden = false;
      }
      const backoffMs = Math.min(2500, JOB_POLL_INTERVAL_MS + state.activeJobConsecutiveErrors * 300);
      scheduleNext(backoffMs);
    } finally {
      inFlight = false;
    }
  };

  state.activeJobPollNow = () => {
    if (token !== state.activeJobPollToken) return;
    if (state.activeJobPollTimer) {
      clearTimeout(state.activeJobPollTimer);
      state.activeJobPollTimer = null;
    }
    pollOnce();
  };

  if (initialDelayMs <= 0) {
    pollOnce();
  } else {
    scheduleNext(initialDelayMs);
  }
}

async function checkAndResumeActiveJob(convId, { fromVisibility = false, savedAnchor = null } = {}) {
  if (!convId) return false;
  try {
    const res = await fetch(
      `/api/chat/active?conversationId=${encodeURIComponent(convId)}`,
      { cache: 'no-store', headers: { Accept: 'application/json' } }
    );
    if (!res.ok) return false;
    const data = await res.json();
    if (state.activeConversationId !== convId) return false;

    const job = data?.job || null;
    if (!job || !job.jobId) {
      if (fromVisibility && !state.isStreaming) {
        await handleLiveConversationUpdate(convId, { savedAnchor });
        if (state.activeConversationId === convId && !state.isStreaming && !state.watchConnected) {
          startConversationWatch(convId);
        }
      }
      return false;
    }

    if (job.status === 'running') {
      if (
        state.activeJobId === job.jobId &&
        state.activeJobAssistantEl &&
        state.activeJobAssistantEl.isConnected
      ) {
        state.activeJobPollNow?.();
        return true;
      }

      el.emptyState.hidden = true;
      el.messageList.hidden = false;

      const assistantEl = createMessageElement({ role: 'assistant', content: '' });
      const bodyEl = assistantEl.querySelector('.msg-assistant-body');
      bodyEl.innerHTML = '<div class="streaming-dots"><span></span><span></span><span></span></div>';
      el.messageList.appendChild(assistantEl);

      renderLiveJobUpdate(assistantEl, job, { force: true });
      scrollToBottom(true);
      startJobPolling(job.jobId, {
        assistantEl,
        viewConvId: convId,
        initialDelayMs: JOB_POLL_INTERVAL_MS,
      });
      return true;
    }

    // Recently completed / errored / stopped job while away
    if (
      state.activeJobId === job.jobId &&
      state.activeJobAssistantEl &&
      state.activeJobAssistantEl.isConnected
    ) {
      finalizeJob(state.activeJobAssistantEl, job, convId);
    } else if (fromVisibility) {
      clearActiveJobSession(job.jobId);
      await handleLiveConversationUpdate(convId, { savedAnchor });
    }
    return false;
  } catch {
    return false;
  }
}

async function resumeSessionJobIfNeeded() {
  const saved = loadActiveJobSession();
  if (!saved || !saved.jobId) return false;

  try {
    const res = await fetch(`/api/chat/job/${encodeURIComponent(saved.jobId)}`, {
      cache: 'no-store',
      headers: { Accept: 'application/json' },
    });
    if (!res.ok) {
      if (res.status === 404) clearActiveJobSession(saved.jobId);
      return false;
    }
    const job = await res.json();
    const targetConvId = job.desktopSourceId || job.conversationId || saved.conversationId || '';

    if (targetConvId) {
      if (job.status !== 'running') {
        clearActiveJobSession(saved.jobId);
      }
      await openConversation(targetConvId, { closeDrawerOnMobile: false });
      return true;
    }

    if (job.status === 'running') {
      el.emptyState.hidden = true;
      el.messageList.hidden = false;
      const assistantEl = createMessageElement({ role: 'assistant', content: '' });
      const bodyEl = assistantEl.querySelector('.msg-assistant-body');
      bodyEl.innerHTML = '<div class="streaming-dots"><span></span><span></span><span></span></div>';
      el.messageList.appendChild(assistantEl);
      renderLiveJobUpdate(assistantEl, job, { force: true });
      scrollToBottom(true);
      startJobPolling(job.jobId, {
        assistantEl,
        viewConvId: null,
        initialDelayMs: JOB_POLL_INTERVAL_MS,
      });
      return true;
    }

    clearActiveJobSession(saved.jobId);
    return false;
  } catch {
    return false;
  }
}

let queueSeq = 0;

function renderQueueBar() {
  if (!el.queueBar) return;
  if (!Array.isArray(state.messageQueue) || state.messageQueue.length === 0) {
    el.queueBar.innerHTML = '';
    el.queueBar.hidden = true;
    return;
  }

  el.queueBar.hidden = false;
  el.queueBar.innerHTML = state.messageQueue
    .map((item) => {
      const attCount = Array.isArray(item.attachments) ? item.attachments.length : 0;
      const preview = String(item.prompt || '').replace(/\s+/g, ' ').trim() || t('composer.attachmentsAria');
      const attTag = attCount > 0 ? `<span class="queue-att-tag">📎 ${attCount}</span>` : '';
      return (
        `<div class="queue-item" data-queue-id="${item.id}">` +
          `<div class="queue-item-main">` +
            `<span class="queue-badge">${escapeHtml(t('composer.queueBadge'))}</span>` +
            `<span class="queue-preview" title="${escapeHtml(preview)}">${escapeHtml(preview)}</span>` +
            attTag +
          `</div>` +
          `<div class="queue-item-actions">` +
            `<button type="button" class="queue-send-now-btn" data-queue-send-now="${item.id}">${escapeHtml(t('composer.queueSendNow'))}</button>` +
            `<button type="button" class="queue-remove-btn" data-queue-remove="${item.id}" aria-label="${escapeHtml(t('composer.queueRemoveAria'))}" title="${escapeHtml(t('common.remove'))}">✕</button>` +
          `</div>` +
        `</div>`
      );
    })
    .join('');
}

function removeQueuedItem(id) {
  const numId = Number(id);
  const before = state.messageQueue.length;
  state.messageQueue = state.messageQueue.filter((item) => item.id !== numId);
  if (state.messageQueue.length !== before) {
    renderQueueBar();
  }
}

async function stopCurrentJob({ silent = false, keepWatch = true } = {}) {
  const targetId = state.activeJobId || state.activeJobConversationId || state.activeConversationId;
  const assistantEl = state.activeJobAssistantEl;
  const convId = state.activeJobConversationId || state.activeConversationId;
  const jobId = state.activeJobId || '';

  detachActiveJobPolling();
  clearActiveJobSession(jobId);

  if (targetId) {
    try {
      await fetch(`/api/chat/${encodeURIComponent(targetId)}/stop`, { method: 'POST' });
    } catch {
      // ignore
    }
  }

  if (assistantEl && assistantEl.isConnected) {
    assistantEl.querySelector('.permission-card')?.remove();
    const bodyEl = assistantEl.querySelector('.msg-assistant-body');
    if (bodyEl && bodyEl.querySelector('.streaming-dots')) {
      bodyEl.innerHTML = `<p style="color:var(--text-muted)">${escapeHtml(t('chat.stopped'))}</p>`;
    } else if (!assistantEl.querySelector('.job-stopped-note')) {
      const note = document.createElement('div');
      note.className = 'job-stopped-note';
      note.textContent = t('chat.responseStopped');
      assistantEl.appendChild(note);
    }
  }

  if (!silent) {
    showToast(t('chat.responseStoppedToast'));
  }
  loadConversations();
  refreshGitStatus();
  if (keepWatch && convId && convId === state.activeConversationId) {
    startConversationWatch(convId);
  }
}

async function stopStreaming() {
  // Keep any queued items in #queueBar so the user can decide to send or remove them
  await stopCurrentJob({ silent: false, keepWatch: true });
}

async function sendQueuedItemNow(id) {
  if (state.queueDispatchingNow) return;
  const numId = Number(id);
  const idx = state.messageQueue.findIndex((item) => item.id === numId);
  if (idx === -1) return;

  const [item] = state.messageQueue.splice(idx, 1);
  renderQueueBar();

  state.queueDispatchingNow = true;
  try {
    if (state.isStreaming || state.activeJobId) {
      await stopCurrentJob({ silent: true, keepWatch: false });
    }
    await sendMessagePayload(item);
  } finally {
    state.queueDispatchingNow = false;
  }
}

async function sendMessagePayload(item) {
  if (!item) return;
  const prompt = String(item.prompt || '').trim();
  const attachmentsToSend = Array.isArray(item.attachments) ? item.attachments : [];
  if (!prompt && attachmentsToSend.length === 0) return;

  closeSlashMenu();
  closeModelPicker();
  stopConversationWatch();

  el.emptyState.hidden = true;
  el.messageList.hidden = false;

  // Append user message immediately (with inline attached images/files)
  const sentAt = new Date().toISOString();
  state.lastSentItem = {
    prompt,
    attachments: attachmentsToSend,
    model: typeof item.model === 'string' ? item.model : state.selectedModel,
    mode: typeof item.mode === 'string' ? item.mode : state.selectedMode,
    effort: typeof item.effort === 'string' ? item.effort : state.selectedEffort,
  };
  state.lastSentItemConvId = state.activeConversationId || null;
  const userMedia = attachmentsToSend.map((a) => ({
    url: a.url,
    name: a.name,
    mimeType: a.mimeType,
  }));
  const userEl = createMessageElement({ role: 'user', content: prompt, media: userMedia, createdAt: sentAt });
  el.messageList.appendChild(userEl);

  // Append live assistant placeholder
  const assistantEl = createMessageElement({ role: 'assistant', content: '' });
  const bodyEl = assistantEl.querySelector('.msg-assistant-body');
  bodyEl.innerHTML = '<div class="streaming-dots"><span></span><span></span><span></span></div>';
  el.messageList.appendChild(assistantEl);
  scrollToBottom(false);

  setStreamingUI(true);
  updateHandoffButtonsVisibility();

  const payload = { prompt };
  if (state.activeConversationId) {
    payload.conversationId = state.activeConversationId;
  } else if (state.selectedWorkspace) {
    payload.workspace = state.selectedWorkspace;
  }
  const chosenModel = typeof item.model === 'string' ? item.model : state.selectedModel;
  const chosenMode = typeof item.mode === 'string' ? item.mode : state.selectedMode;
  const chosenEffort = typeof item.effort === 'string' ? item.effort : state.selectedEffort;
  if (chosenModel) {
    payload.model = chosenModel;
  }
  if (chosenMode) {
    payload.mode = chosenMode;
  }
  if (chosenEffort) {
    payload.effort = chosenEffort;
  }
  if (attachmentsToSend.length > 0) {
    payload.attachments = attachmentsToSend.map(({ path, name, mimeType }) => ({
      path,
      name,
      mimeType,
    }));
  }

  try {
    const response = await fetch('/api/chat', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
      },
      body: JSON.stringify(payload),
    });

    let data = null;
    try {
      data = await response.json();
    } catch {
      // ignore non-JSON
    }

    if (!response.ok || !data?.jobId) {
      const msg = data?.error || data?.message || t('chat.requestFailed', { status: response.status });
      throw new Error(msg);
    }

    const viewConvId = state.activeConversationId || data.conversationId || null;
    if (!state.activeConversationId && data.conversationId) {
      state.activeConversationId = data.conversationId;
      history.replaceState(null, '', `#c=${encodeURIComponent(data.conversationId)}`);
      updateHandoffButtonsVisibility();
    }

    startJobPolling(data.jobId, {
      assistantEl,
      userEl,
      retryItem: state.lastSentItem,
      viewConvId,
      initialDelayMs: 350,
    });
  } catch (err) {
    setStreamingUI(false);
    bodyEl.innerHTML = '';
    const errDiv = createErrorBannerWithRetry(err?.message || t('chat.requestStartFailed'), state.lastSentItem, {
      userEl,
      assistantEl,
    });
    assistantEl.appendChild(errDiv);
    renderMessageFooter(assistantEl, {
      createdAt: new Date().toISOString(),
      role: 'assistant',
      rawText: '',
    });
    if (state.activeConversationId) {
      startConversationWatch(state.activeConversationId);
    }
  }
}

async function sendPrompt(promptText) {
  if (state.pendingAttachments.some((a) => a.uploading)) {
    showToast(t('composer.attachUploading'));
    return;
  }

  const attachmentsToSend = state.pendingAttachments
    .filter((a) => !a.uploading && a.path)
    .map((a) => ({ path: a.path, name: a.name, mimeType: a.mimeType, url: a.url }));

  let prompt = (promptText ?? el.promptInput.value).trim();
  if (!prompt && attachmentsToSend.length > 0) {
    prompt = t('composer.attachDefaultPrompt');
  }
  if (!prompt) return;

  const item = {
    id: ++queueSeq,
    prompt,
    attachments: attachmentsToSend,
    mode: state.selectedMode,
    model: state.selectedModel,
    effort: state.selectedEffort,
  };

  el.promptInput.value = '';
  autoResizeInput();
  state.pendingAttachments = [];
  renderAttachmentBar();
  updateSendButtonState();

  if (state.isStreaming) {
    closeSlashMenu();
    closeModelPicker();
    state.messageQueue.push(item);
    renderQueueBar();
    showToast(t('composer.queuedToast'));
    return;
  }

  await sendMessagePayload(item);
}

/* ---------------- 1. File / Photo Upload ---------------- */

let attachmentSeq = 0;

function renderAttachmentBar() {
  if (state.pendingAttachments.length === 0) {
    el.attachmentBar.innerHTML = '';
    el.attachmentBar.hidden = true;
    return;
  }

  el.attachmentBar.hidden = false;
  el.attachmentBar.innerHTML = state.pendingAttachments
    .map((att) => {
      const isImg = String(att.mimeType || '').toLowerCase().startsWith('image/');
      const thumbHtml =
        isImg && att.url
          ? `<img class="attachment-thumb" src="${escapeHtml(sanitizeUrl(att.url))}" alt="${escapeHtml(att.name)}">`
          : `<span class="attachment-file-icon" aria-hidden="true">${isImg ? '🖼️' : '📄'}</span>`;
      const metaText = att.uploading ? t('common.loading') : formatBytes(att.size);
      return (
        `<div class="attachment-chip${att.uploading ? ' uploading' : ''}" data-att-id="${att.id}">` +
          thumbHtml +
          `<div class="attachment-info">` +
            `<span class="attachment-name">${escapeHtml(att.name)}</span>` +
            `<span class="attachment-size">${escapeHtml(metaText)}</span>` +
          `</div>` +
          `<button type="button" class="attachment-remove" data-remove-att-id="${att.id}" aria-label="${escapeHtml(t('composer.attachRemoveAria'))}">×</button>` +
        `</div>`
      );
    })
    .join('');
}

async function compressImageBlobIfBeneficial(blob, fileName, { maxDim = 1600, quality = 0.82 } = {}) {
  const mime = String(blob.type || '').toLowerCase();
  const lowerName = String(fileName || '').toLowerCase();
  const isCompressible =
    mime === 'image/jpeg' ||
    mime === 'image/jpg' ||
    mime === 'image/png' ||
    mime === 'image/webp' ||
    (!mime && /\.(jpe?g|png|webp)$/.test(lowerName));
  if (!isCompressible || blob.size < 180 * 1024) {
    return { blob, name: fileName };
  }

  let objectUrl = '';
  try {
    objectUrl = URL.createObjectURL(blob);
    const img = await new Promise((resolve, reject) => {
      const elImg = new Image();
      elImg.onload = () => resolve(elImg);
      elImg.onerror = () => reject(new Error('image decode failed'));
      elImg.src = objectUrl;
    });

    const srcW = img.naturalWidth || img.width || 0;
    const srcH = img.naturalHeight || img.height || 0;
    if (srcW <= 0 || srcH <= 0) {
      return { blob, name: fileName };
    }

    const scale = Math.min(1, maxDim / Math.max(srcW, srcH));
    const dstW = Math.max(1, Math.round(srcW * scale));
    const dstH = Math.max(1, Math.round(srcH * scale));

    const canvas = document.createElement('canvas');
    canvas.width = dstW;
    canvas.height = dstH;
    const ctx = canvas.getContext('2d');
    if (!ctx) return { blob, name: fileName };

    // Fill white behind transparent PNGs before encoding JPEG
    ctx.fillStyle = '#ffffff';
    ctx.fillRect(0, 0, dstW, dstH);
    ctx.drawImage(img, 0, 0, dstW, dstH);

    const compressed = await new Promise((resolve) => {
      canvas.toBlob((b) => resolve(b), 'image/jpeg', quality);
    });
    if (!compressed || compressed.size >= blob.size) {
      return { blob, name: fileName };
    }

    const nextName = /\.[a-z0-9]+$/i.test(fileName)
      ? fileName.replace(/\.[a-z0-9]+$/i, '.jpg')
      : `${fileName || 'image'}.jpg`;
    return { blob: compressed, name: nextName };
  } catch {
    return { blob, name: fileName };
  } finally {
    if (objectUrl) URL.revokeObjectURL(objectUrl);
  }
}

async function uploadSingleFile(file) {
  const id = ++attachmentSeq;
  const entry = {
    id,
    name: file.name || 'dosya',
    mimeType: file.type || '',
    size: file.size || 0,
    path: '',
    url: '',
    uploading: true,
  };
  state.pendingAttachments.push(entry);
  renderAttachmentBar();
  updateSendButtonState();

  try {
    // Buffer file bytes in memory before building FormData so iOS Safari / WKWebView
    // cannot revoke the temporary file handle mid-upload when the picker closes.
    let uploadBlob = file;
    let uploadName = file.name || 'upload.bin';
    try {
      const buf = await file.arrayBuffer();
      uploadBlob = new Blob([buf], { type: file.type || 'application/octet-stream' });
    } catch {
      uploadBlob = file;
    }

    const optimized = await compressImageBlobIfBeneficial(uploadBlob, uploadName);
    uploadBlob = optimized.blob;
    uploadName = optimized.name;

    const formData = new FormData();
    formData.append('file', uploadBlob, uploadName);
    const res = await fetch('/api/upload', {
      method: 'POST',
      body: formData,
    });
    let body = null;
    try {
      body = await res.json();
    } catch {
      // ignore non-JSON
    }
    if (!res.ok) {
      throw new Error(body?.error || body?.message || t('composer.uploadFailed', { status: res.status }));
    }
    const target = state.pendingAttachments.find((a) => a.id === id);
    if (!target) return; // removed while uploading
    target.path = body.path || '';
    target.url = body.url || '';
    target.name = body.name || target.name;
    target.mimeType = body.mimeType || target.mimeType;
    target.size = typeof body.size === 'number' ? body.size : target.size;
    target.uploading = false;
    renderAttachmentBar();
    updateSendButtonState();
  } catch (err) {
    console.error('[upload] failed:', err);
    state.pendingAttachments = state.pendingAttachments.filter((a) => a.id !== id);
    renderAttachmentBar();
    updateSendButtonState();
    showToast(t('composer.fileUploadError', { message: err.message || t('common.connectionError') }), 5000);
  }
}

async function handleFileSelection(fileList) {
  if (!fileList || fileList.length === 0) return;
  const files = Array.from(fileList);
  await Promise.allSettled(files.map((file) => uploadSingleFile(file)));
}

/* ---------------- 2. Git Status & Diff Sheet ---------------- */

function getActiveWorkspacePath() {
  if (state.panelWorkspaceOverride) {
    return normalizeWorkspacePath(state.panelWorkspaceOverride);
  }
  if (state.activeConversation) {
    if (Array.isArray(state.activeConversation.workspaces) && state.activeConversation.workspaces.length > 0) {
      return normalizeWorkspacePath(state.activeConversation.workspaces[0]);
    }
    if (state.activeConversation.project) {
      const match = state.workspaces.find((w) => w.name === state.activeConversation.project);
      if (match && match.path) return normalizeWorkspacePath(match.path);
    }
  }
  if (state.selectedWorkspace) {
    return normalizeWorkspacePath(state.selectedWorkspace);
  }
  if (state.workspaces.length > 0 && state.workspaces[0].path) {
    return normalizeWorkspacePath(state.workspaces[0].path);
  }
  return '';
}

function updateGitBadge(count) {
  state.gitChangedCount = Math.max(0, Number(count) || 0);
  updateRightPanelBadges();
}

function getGitStatusPillInfo(file) {
  const status = String(file.status || '').toLowerCase();
  const code = String(file.code || '').trim();
  if (status === 'untracked' || code === '??' || code === '?') {
    return { label: '?', cls: 'status-Q' };
  }
  if (status === 'added' || code === 'A') {
    return { label: 'A', cls: 'status-A' };
  }
  if (status === 'deleted' || code === 'D') {
    return { label: 'D', cls: 'status-D' };
  }
  if (status === 'renamed' || code.startsWith('R')) {
    return { label: 'R', cls: 'status-R' };
  }
  return { label: 'M', cls: 'status-M' };
}

function splitFilePath(relPath) {
  const idx = relPath.lastIndexOf('/');
  if (idx === -1) return { dir: '', base: relPath };
  return { dir: relPath.slice(0, idx + 1), base: relPath.slice(idx + 1) };
}

function renderUnifiedDiffHtml(diffText, truncated) {
  if (!diffText || !diffText.trim()) {
    return `<div class="git-diff-loading">${escapeHtml(t('git.diffEmpty'))}</div>`;
  }
  const lines = String(diffText).replace(/\r\n/g, '\n').split('\n');
  const linesHtml = lines
    .map((line) => {
      let cls = 'diff-line';
      if (line.startsWith('@@')) {
        cls += ' diff-line-hunk';
      } else if (line.startsWith('+++') || line.startsWith('---') || line.startsWith('diff ') || line.startsWith('index ')) {
        cls += ' diff-line-meta';
      } else if (line.startsWith('+')) {
        cls += ' diff-line-add';
      } else if (line.startsWith('-')) {
        cls += ' diff-line-del';
      }
      return `<div class="${cls}">${escapeHtml(line || ' ')}</div>`;
    })
    .join('');

  const truncHtml = truncated
    ? `<div class="git-diff-truncated">${escapeHtml(t('git.diffTruncated'))}</div>`
    : '';

  return `<div class="git-diff-view">${linesHtml}</div>${truncHtml}`;
}

function renderGitSheet() {
  const ws = getActiveWorkspacePath();
  if (!ws) {
    el.gitBranchBadge.hidden = true;
    el.gitSubtitle.textContent = t('panel.noActiveProject');
    el.gitContent.innerHTML = `<div class="empty-artifacts">${escapeHtml(t('git.selectProject'))}</div>`;
    return;
  }

  const data = state.gitStatus;
  if (!data || data.workspace !== ws) {
    el.gitBranchBadge.hidden = true;
    el.gitSubtitle.textContent = basename(ws);
    el.gitContent.innerHTML = `<div class="empty-artifacts">${escapeHtml(t('git.loading'))}</div>`;
    return;
  }

  if (data.error) {
    el.gitBranchBadge.hidden = true;
    el.gitSubtitle.textContent = basename(ws);
    el.gitContent.innerHTML = `<div class="error-banner">${escapeHtml(data.error)}</div>`;
    return;
  }

  if (!data.isGitRepo) {
    el.gitBranchBadge.hidden = true;
    el.gitSubtitle.textContent = basename(ws);
    el.gitContent.innerHTML = `<div class="empty-artifacts">${escapeHtml(t('git.notRepo'))}</div>`;
    return;
  }

  if (data.branch) {
    el.gitBranchBadge.textContent = data.branch;
    el.gitBranchBadge.hidden = false;
  } else {
    el.gitBranchBadge.hidden = true;
  }

  const files = Array.isArray(data.files) ? data.files : [];
  el.gitSubtitle.textContent = t('git.changesCount', { ws: basename(ws), count: files.length });

  if (files.length === 0) {
    el.gitContent.innerHTML = `<div class="empty-artifacts">${escapeHtml(t('git.cleanTree'))}</div>`;
    return;
  }

  const listHtml = files
    .map((f) => {
      const pill = getGitStatusPillInfo(f);
      const { dir, base } = splitFilePath(f.path || '');
      const safePath = escapeHtml(f.path || '');
      return (
        `<div class="git-file-item" data-git-file="${safePath}">` +
          `<button type="button" class="git-file-header" aria-expanded="false">` +
            `<span class="git-status-pill ${pill.cls}">${escapeHtml(pill.label)}</span>` +
            `<span class="git-file-path" title="${safePath}">` +
              (dir ? `<span class="git-file-dir">${escapeHtml(dir)}</span>` : '') +
              `<span class="git-file-base">${escapeHtml(base)}</span>` +
            `</span>` +
            `<svg class="git-file-chevron" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">` +
              `<path d="M9 6l6 6-6 6"/>` +
            `</svg>` +
          `</button>` +
          `<div class="git-diff-container" hidden></div>` +
        `</div>`
      );
    })
    .join('');

  el.gitContent.innerHTML = `<div class="git-file-list">${listHtml}</div>`;
}

async function refreshGitStatus({ renderSheet = false } = {}) {
  const ws = getActiveWorkspacePath();
  if (!ws) {
    state.gitStatus = null;
    updateGitBadge(0);
    if (renderSheet || (state.rightPanelOpen && state.rightPanelTab === 'git')) renderGitSheet();
    return;
  }

  state.gitDiffCache.clear();
  try {
    const data = await fetchJson(`/api/git/status?workspace=${encodeURIComponent(ws)}`);
    if (getActiveWorkspacePath() !== ws) return;
    state.gitStatus = {
      workspace: ws,
      isGitRepo: Boolean(data?.isGitRepo),
      branch: data?.branch || '',
      files: Array.isArray(data?.files) ? data.files : [],
    };
    updateGitBadge(state.gitStatus.isGitRepo ? state.gitStatus.files.length : 0);
  } catch (err) {
    if (getActiveWorkspacePath() !== ws) return;
    state.gitStatus = { workspace: ws, isGitRepo: false, branch: '', files: [], error: err.message };
    updateGitBadge(0);
  }

  if (renderSheet || (state.rightPanelOpen && state.rightPanelTab === 'git')) {
    renderGitSheet();
  }
}

async function toggleGitFileDiff(itemEl, filePath) {
  const headerBtn = itemEl.querySelector('.git-file-header');
  const diffContainer = itemEl.querySelector('.git-diff-container');
  const isExpanded = itemEl.classList.contains('expanded');

  if (isExpanded) {
    itemEl.classList.remove('expanded');
    if (headerBtn) headerBtn.setAttribute('aria-expanded', 'false');
    if (diffContainer) diffContainer.hidden = true;
    return;
  }

  itemEl.classList.add('expanded');
  if (headerBtn) headerBtn.setAttribute('aria-expanded', 'true');
  if (!diffContainer) return;
  diffContainer.hidden = false;

  const ws = getActiveWorkspacePath();
  const cacheKey = `${ws}::${filePath}`;
  if (state.gitDiffCache.has(cacheKey)) {
    const cached = state.gitDiffCache.get(cacheKey);
    diffContainer.innerHTML = renderUnifiedDiffHtml(cached.diff, cached.truncated);
    return;
  }

  diffContainer.innerHTML = `<div class="git-diff-loading">${escapeHtml(t('git.diffLoading'))}</div>`;
  try {
    const params = new URLSearchParams({ workspace: ws, file: filePath });
    const data = await fetchJson(`/api/git/diff?${params.toString()}`);
    state.gitDiffCache.set(cacheKey, {
      diff: data?.diff || '',
      truncated: Boolean(data?.truncated),
    });
    if (itemEl.classList.contains('expanded')) {
      diffContainer.innerHTML = renderUnifiedDiffHtml(data?.diff || '', Boolean(data?.truncated));
    }
  } catch (err) {
    if (itemEl.classList.contains('expanded')) {
      diffContainer.innerHTML = `<div class="git-diff-loading" style="color:#fca5a5">${escapeHtml(err.message)}</div>`;
    }
  }
}

/* ---------------- 3. Live Conversation Watch ---------------- */

function setLiveIndicator(connected) {
  state.watchConnected = Boolean(connected);
  el.liveIndicator.hidden = !state.watchConnected;
}

function stopConversationWatch() {
  if (state.watchEventSource) {
    state.watchEventSource.close();
    state.watchEventSource = null;
  }
  state.watchConversationId = null;
  state.watchRefreshQueued = false;
  setLiveIndicator(false);
}

async function handleLiveConversationUpdate(convId, { savedAnchor = null } = {}) {
  if (!convId || state.isStreaming || state.activeConversationId !== convId) return;
  if (state.watchRefreshInFlight) {
    state.watchRefreshQueued = true;
    return;
  }
  state.watchRefreshInFlight = true;
  try {
    const conv = await fetchJson(
      `/api/conversations/${encodeURIComponent(convId)}?tail=${MESSAGE_PAGE_SIZE}`
    );
    if (state.isStreaming || state.activeConversationId !== convId) return;

    const nextSig = computeConversationFingerprint(conv);
    const unchanged = Boolean(nextSig) && nextSig === state.lastRenderedConvSig;

    state.activeConversation = conv;
    updateTopbarForConversation(conv);

    if (unchanged) {
      if (savedAnchor) {
        restoreScrollAnchor(savedAnchor);
      }
      updateScrollButton();
      return;
    }

    const anchor =
      savedAnchor && savedAnchor.convId === convId
        ? savedAnchor
        : captureScrollAnchor();

    state.lastRenderedConvSig = nextSig;
    state.hasMoreMessages = Boolean(conv.hasMore);
    state.oldestStepIndex =
      typeof conv.oldestStepIndex === 'number' ? conv.oldestStepIndex : -1;
    state.totalMessages =
      typeof conv.totalMessages === 'number'
        ? conv.totalMessages
        : Array.isArray(conv.messages)
          ? conv.messages.length
          : 0;

    renderMessages(conv.messages || [], { hasMore: state.hasMoreMessages });
    renderArtifactsSheet(conv);
    if (anchor) {
      restoreScrollAnchor(anchor, { pinMedia: anchor.wasNearBottom });
    }
    updateScrollButton();
    refreshGitStatus();
  } catch {
    // ignore transient refresh errors
  } finally {
    state.watchRefreshInFlight = false;
    if (state.watchRefreshQueued) {
      state.watchRefreshQueued = false;
      if (!state.isStreaming && state.activeConversationId === convId) {
        handleLiveConversationUpdate(convId);
      }
    }
  }
}

function startConversationWatch(id) {
  if (!id || state.isStreaming || typeof EventSource === 'undefined') {
    stopConversationWatch();
    return;
  }
  if (state.watchEventSource && state.watchConversationId === id) {
    return;
  }
  stopConversationWatch();

  state.watchConversationId = id;
  const es = new EventSource(`/api/conversations/${encodeURIComponent(id)}/watch`);
  state.watchEventSource = es;

  es.onopen = () => {
    if (state.watchEventSource !== es) return;
    setLiveIndicator(true);
  };

  es.addEventListener('update', () => {
    if (state.watchEventSource !== es) return;
    handleLiveConversationUpdate(id);
  });

  es.onerror = () => {
    if (state.watchEventSource !== es) return;
    setLiveIndicator(false);
  };
}

/* ---------------- 4. PWA Web Push Notifications ---------------- */

function urlBase64ToUint8Array(base64String) {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const rawData = atob(base64);
  const outputArray = new Uint8Array(rawData.length);
  for (let i = 0; i < rawData.length; i++) {
    outputArray[i] = rawData.charCodeAt(i);
  }
  return outputArray;
}

function isIosDevice() {
  return (
    /iPad|iPhone|iPod/.test(navigator.userAgent) ||
    (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
  );
}

function isStandaloneMode() {
  return (
    window.matchMedia('(display-mode: standalone)').matches ||
    window.navigator.standalone === true
  );
}

function updatePushUI({ hint = '' } = {}) {
  el.pushToggleBtn.setAttribute('aria-checked', String(state.pushSubscribed));
  el.pushToggleBtn.disabled = !state.pushSupported || state.pushBusy;

  if (!state.pushSupported) {
    el.pushStatusText.textContent = t('push.unsupported');
    el.pushTestBtn.hidden = true;
  } else if (state.pushBusy) {
    el.pushStatusText.textContent = t('push.busy');
    el.pushTestBtn.hidden = !state.pushSubscribed;
  } else if (state.pushSubscribed) {
    el.pushStatusText.textContent = t('push.on');
    el.pushTestBtn.hidden = false;
  } else {
    el.pushStatusText.textContent = t('push.off');
    el.pushTestBtn.hidden = true;
  }

  if (hint) {
    el.pushHint.textContent = hint;
    el.pushHint.hidden = false;
  } else {
    el.pushHint.textContent = '';
    el.pushHint.hidden = true;
  }
}

async function initServiceWorkerAndPush() {
  const hasSw = 'serviceWorker' in navigator;
  const hasPush = 'PushManager' in window && 'Notification' in window;

  if (hasSw) {
    try {
      state.swRegistration = await navigator.serviceWorker.register('/sw.js');
    } catch {
      // ignore SW registration failure in unsupported contexts
    }
  }

  if (!hasSw || !hasPush) {
    state.pushSupported = false;
    state.pushSubscribed = false;
    const hint =
      isIosDevice() && !isStandaloneMode()
        ? t('push.iosHint')
        : t('push.browserUnsupported');
    updatePushUI({ hint });
    return;
  }

  state.pushSupported = true;
  try {
    const reg = state.swRegistration || (await navigator.serviceWorker.ready);
    state.swRegistration = reg;
    const existing = await reg.pushManager.getSubscription();
    state.pushSubscribed = Boolean(existing);
  } catch {
    state.pushSubscribed = false;
  }
  updatePushUI();
}

async function handlePushToggle() {
  if (!state.pushSupported || state.pushBusy) return;
  state.pushBusy = true;
  updatePushUI();

  try {
    const reg = state.swRegistration || (await navigator.serviceWorker.ready);
    state.swRegistration = reg;

    if (state.pushSubscribed) {
      const existing = await reg.pushManager.getSubscription();
      if (existing) {
        await fetch('/api/push/unsubscribe', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ endpoint: existing.endpoint }),
        }).catch(() => {});
        await existing.unsubscribe();
      }
      state.pushSubscribed = false;
      showToast(t('push.disabledToast'));
      updatePushUI();
      return;
    }

    const permission = await Notification.requestPermission();
    if (permission !== 'granted') {
      state.pushSubscribed = false;
      updatePushUI({ hint: t('push.deniedHint') });
      showToast(t('push.deniedToast'));
      return;
    }

    const keyData = await fetchJson('/api/push/vapid-public-key');
    if (!keyData?.publicKey) {
      throw new Error(t('push.vapidFailed'));
    }

    const sub = await reg.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(keyData.publicKey),
    });

    await fetchJson('/api/push/subscribe', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(sub.toJSON()),
    });

    state.pushSubscribed = true;
    showToast(t('push.enabledToast'));
    updatePushUI();
  } catch (err) {
    showToast(t('push.errorToast', { message: err.message }));
    updatePushUI({ hint: err.message });
  } finally {
    state.pushBusy = false;
    updatePushUI({ hint: el.pushHint.hidden ? '' : el.pushHint.textContent });
  }
}

async function handlePushTest() {
  if (state.pushBusy) return;
  el.pushTestBtn.disabled = true;
  const origLabel = el.pushTestBtn.textContent;
  el.pushTestBtn.textContent = t('push.sending');
  try {
    const res = await fetchJson('/api/push/test', { method: 'POST' });
    if (res?.sent > 0) {
      showToast(t('push.testSent'));
    } else if (res?.errors?.length > 0) {
      showToast(t('push.errorToast', { message: res.errors[0] }));
    } else {
      showToast(t('push.noActiveSub'));
    }
  } catch (err) {
    showToast(t('push.testFailed', { message: err.message }));
  } finally {
    el.pushTestBtn.disabled = false;
    el.pushTestBtn.textContent = t('settings.pushTest');
  }
}

/* ---------------- 5. Mode Selector & Quick Slash Commands ---------------- */

function renderModeSelector() {
  const pills = el.modeSelector.querySelectorAll('.mode-pill');
  for (const btn of pills) {
    const active = btn.dataset.mode === state.selectedMode;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-checked', String(active));
  }
}

function setSelectedMode(mode) {
  const next = VALID_MODES.has(mode) ? mode : '';
  state.selectedMode = next;
  localStorage.setItem(STORAGE_KEYS.mode, next);
  renderModeSelector();
  renderActiveConfigPills();
}

function formatEffortLabel(effort) {
  switch (String(effort || '').toLowerCase()) {
    case 'low':
      return 'Low';
    case 'medium':
      return 'Med';
    case 'high':
      return 'High';
    case 'xhigh':
      return 'XHigh';
    case 'max':
      return 'Max';
    default:
      return '';
  }
}

function parseEffortFromModelId(modelId) {
  if (!modelId || typeof modelId !== 'string') return '';
  const match = modelId.trim().match(EFFORT_SUFFIX_RE);
  if (!match) return '';
  const eff = match[1].toLowerCase();
  return VALID_EFFORTS.has(eff) ? eff : '';
}

function getModelBaseId(modelId) {
  if (!modelId || typeof modelId !== 'string') return '';
  return modelId.trim().replace(EFFORT_SUFFIX_RE, '');
}

function findModelVariantForEffort(currentModelId, targetEffort) {
  if (!currentModelId || !targetEffort || !Array.isArray(state.models) || state.models.length === 0) {
    return null;
  }
  const base = getModelBaseId(currentModelId).toLowerCase();
  const targetId = `${base}-${String(targetEffort).toLowerCase()}`;
  return state.models.find((m) => String(m.id || '').toLowerCase() === targetId) || null;
}

function getCleanBaseModelName(modelId) {
  if (!modelId) return '';
  const found = state.models.find((m) => m.id === modelId);
  let label = (found?.label || modelId || '').trim();
  label = label.replace(/\s*\((Low|Medium|Med|High|XHigh|Max)\)\s*$/i, '').trim();
  return label || modelId;
}

function formatActiveModelDisplay() {
  if (!state.selectedModel) {
    return state.modelsLoaded ? t('composer.modelSelect') : t('composer.modelLoading');
  }
  const baseName = getCleanBaseModelName(state.selectedModel);
  const eff = state.selectedEffort || parseEffortFromModelId(state.selectedModel);
  const effLabel = formatEffortLabel(eff);
  return effLabel ? `${baseName} · ${effLabel}` : baseName;
}

function renderActiveModelChip() {
  if (!el.activeModelChipLabel) return;
  const display = formatActiveModelDisplay();
  el.activeModelChipLabel.textContent = display;
  if (el.activeModelChip) {
    const found = state.models.find((m) => m.id === state.selectedModel);
    const full = found?.label || state.selectedModel || t('composer.modelSelect');
    el.activeModelChip.title = t('composer.activeModelTitleFull', { model: full });
  }
}

function renderEffortSelector() {
  if (!el.effortSelector) return;
  const pills = el.effortSelector.querySelectorAll('.mode-pill');
  for (const btn of pills) {
    const active = (btn.dataset.effort || '') === state.selectedEffort;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-checked', String(active));
  }
}

function setSelectedModel(modelId, { notify = false } = {}) {
  const next = typeof modelId === 'string' ? modelId.trim() : '';
  state.selectedModel = next;
  localStorage.setItem(STORAGE_KEYS.model, next);

  if (el.modelSelect && el.modelSelect.value !== next) {
    el.modelSelect.value = next;
  }

  // Sync effort pill automatically when model ID carries an effort suffix
  const suffixEffort = parseEffortFromModelId(next);
  if (suffixEffort) {
    state.selectedEffort = suffixEffort;
    localStorage.setItem(STORAGE_KEYS.effort, suffixEffort);
  }

  renderEffortSelector();
  renderActiveConfigPills();
  if (state.modelPickerOpen) {
    renderModelPicker();
  }
  if (notify) {
    showToast(`Model: ${formatActiveModelDisplay()}`);
  }
}

function setSelectedEffort(effort) {
  const next = String(effort || '').toLowerCase();
  if (!VALID_EFFORTS.has(next)) return;

  state.selectedEffort = next;
  localStorage.setItem(STORAGE_KEYS.effort, next);

  // If the current model has a matching effort variant (e.g. gemini-4-neon-medium -> gemini-4-neon-high), switch to it too
  if (state.selectedModel) {
    const variant = findModelVariantForEffort(state.selectedModel, next);
    if (variant && variant.id !== state.selectedModel) {
      state.selectedModel = variant.id;
      localStorage.setItem(STORAGE_KEYS.model, state.selectedModel);
      if (el.modelSelect) {
        el.modelSelect.value = state.selectedModel;
      }
    }
  }

  renderEffortSelector();
  renderActiveConfigPills();
  if (state.modelPickerOpen) {
    renderModelPicker();
  }
}

function renderModelPicker() {
  if (!el.modelPickerMenu) return;
  const headerHtml =
    `<div class="model-picker-header">` +
      `<span class="model-picker-title">${escapeHtml(t('modelPicker.title'))}${state.models.length ? ` (${state.models.length})` : ''}</span>` +
      `<button type="button" class="model-picker-close" data-model-picker-close="1" aria-label="${escapeHtml(t('modelPicker.closeAria'))}">×</button>` +
    `</div>`;

  if (!state.modelsLoaded) {
    el.modelPickerMenu.innerHTML = `${headerHtml}<div class="model-picker-empty">${escapeHtml(t('modelPicker.loading'))}</div>`;
    return;
  }

  if (state.models.length === 0) {
    el.modelPickerMenu.innerHTML = `${headerHtml}<div class="model-picker-empty">${escapeHtml(t('modelPicker.empty'))}</div>`;
    return;
  }

  const itemsHtml = state.models
    .map((m) => {
      const isActive = m.id === state.selectedModel;
      const baseName = getCleanBaseModelName(m.id);
      const eff = parseEffortFromModelId(m.id);
      const effLabel = formatEffortLabel(eff);
      const effBadge = effLabel
        ? `<span class="model-picker-effort-tag">${escapeHtml(effLabel)}</span>`
        : '';
      return (
        `<button type="button" class="model-picker-item${isActive ? ' active' : ''}" role="option" aria-selected="${String(isActive)}" data-pick-model="${escapeHtml(m.id)}">` +
          `<span class="model-picker-item-main">` +
            `<span class="model-picker-item-top">` +
              `<span class="model-picker-name">${escapeHtml(baseName)}</span>` +
              effBadge +
            `</span>` +
            `<span class="model-picker-id">${escapeHtml(m.id)}</span>` +
          `</span>` +
          `<span class="model-picker-check" aria-hidden="true">${isActive ? '✓' : ''}</span>` +
        `</button>`
      );
    })
    .join('');

  el.modelPickerMenu.innerHTML = `${headerHtml}<div class="model-picker-list">${itemsHtml}</div>`;
}

function openModelPicker() {
  if (!el.modelPickerMenu) return;
  closeSlashMenu();
  closeSettings();
  renderModelPicker();
  el.modelPickerMenu.hidden = false;
  state.modelPickerOpen = true;
  if (el.activeModelChip) {
    el.activeModelChip.setAttribute('aria-expanded', 'true');
  }
  const activeItem = el.modelPickerMenu.querySelector('.model-picker-item.active');
  if (activeItem) {
    requestAnimationFrame(() => {
      activeItem.scrollIntoView({ block: 'nearest' });
    });
  }
}

function closeModelPicker() {
  if (!state.modelPickerOpen) return;
  state.modelPickerOpen = false;
  if (el.modelPickerMenu) {
    el.modelPickerMenu.hidden = true;
  }
  if (el.activeModelChip) {
    el.activeModelChip.setAttribute('aria-expanded', 'false');
  }
}

function toggleModelPicker() {
  if (state.modelPickerOpen) {
    closeModelPicker();
  } else {
    openModelPicker();
  }
}

/* ---------------- Usage Stats Modal ---------------- */

function formatTokenCount(n) {
  const num = Number(n) || 0;
  if (num >= 1_000_000_000) return `${(num / 1_000_000_000).toFixed(1).replace(/\.0$/, '')}B`;
  if (num >= 1_000_000) return `${(num / 1_000_000).toFixed(1).replace(/\.0$/, '')}M`;
  if (num >= 1_000) return `${(num / 1_000).toFixed(num >= 100_000 ? 0 : 1).replace(/\.0$/, '')}K`;
  return String(num);
}

function calcCacheRate(bucket) {
  if (!bucket) return 0;
  const denom = (Number(bucket.inputTokens) || 0) + (Number(bucket.cacheReadTokens) || 0);
  if (denom <= 0) return 0;
  return Math.round(((Number(bucket.cacheReadTokens) || 0) / denom) * 100);
}

function renderUsageCardHtml(title, bucket, emptyLabel = t('common.noData'), { featured = false, badge = '' } = {}) {
  const cardCls = `usage-card${featured ? ' usage-card-featured' : ''}`;
  if (!bucket) {
    return `
      <div class="${cardCls}">
        <div class="usage-card-top">
          <span class="usage-card-title">${escapeHtml(title)}</span>
          ${badge ? `<span class="usage-window-pill">${escapeHtml(badge)}</span>` : ''}
        </div>
        <div class="usage-card-total">—</div>
        <div class="usage-card-meta"><span>${escapeHtml(emptyLabel)}</span></div>
      </div>
    `;
  }
  const cacheRate = calcCacheRate(bucket);
  const turns = Number(bucket.turns) || 0;
  const turnsText = t('usage.turns', { count: turns });
  const rightPill = badge
    ? `<span class="usage-turn-pill">${escapeHtml(badge)} • ${escapeHtml(turnsText)}</span>`
    : `<span class="usage-turn-pill">${escapeHtml(turnsText)}</span>`;
  return `
    <div class="${cardCls}">
      <div class="usage-card-top">
        <span class="usage-card-title">${escapeHtml(title)}</span>
        ${rightPill}
      </div>
      <div class="usage-card-total">${escapeHtml(formatTokenCount(bucket.totalTokens))}</div>
      <div class="usage-card-meta">
        <span>${escapeHtml(t('usage.input'))}: <strong>${escapeHtml(formatTokenCount(bucket.inputTokens))}</strong> • ${escapeHtml(t('usage.output'))}: <strong>${escapeHtml(formatTokenCount(bucket.outputTokens))}</strong></span>
        <span>${escapeHtml(t('usage.cache'))}: <strong>${escapeHtml(formatTokenCount(bucket.cacheReadTokens))}</strong> (${cacheRate}%)</span>
      </div>
    </div>
  `;
}

function formatLocalClockTime(isoStr) {
  if (!isoStr) return '';
  const dt = new Date(isoStr);
  if (Number.isNaN(dt.getTime())) return isoStr;
  return dt.toLocaleTimeString(getLocale(), { hour: '2-digit', minute: '2-digit' });
}

function renderUsageRateLimitsHtml(rateLimits) {
  if (!Array.isArray(rateLimits) || rateLimits.length === 0) return '';
  const itemsHtml = rateLimits
    .slice(0, 6)
    .map((ev) => {
      const modelName = ev?.model ? getCleanBaseModelName(ev.model) || ev.model : t('common.general');
      const occurred = ev?.occurredAt ? formatRelativeTime(ev.occurredAt) || formatLocalClockTime(ev.occurredAt) : '';
      const reset = ev?.resetAt ? t('usage.reset', { time: formatLocalClockTime(ev.resetAt) }) : '';
      const meta = [occurred, reset].filter(Boolean).join(' • ');
      return `
        <div class="usage-rate-item">
          <div class="usage-rate-head">
            <span class="usage-rate-model">${escapeHtml(modelName)}</span>
            ${meta ? `<span class="usage-rate-time">${escapeHtml(meta)}</span>` : ''}
          </div>
          <div class="usage-rate-msg">${escapeHtml(ev?.message || t('usage.rateLimitDefaultMsg'))}</div>
        </div>
      `;
    })
    .join('');

  return `
    <div class="usage-rate-alerts" role="alert">
      <div class="usage-rate-title">${escapeHtml(t('usage.rateLimitTitle', { count: rateLimits.length }))}</div>
      <div class="usage-rate-list">${itemsHtml}</div>
    </div>
  `;
}

function renderUsageModalContent(data) {
  const rateLimitsHtml = renderUsageRateLimitsHtml(data?.rateLimits);

  const last5hHtml = renderUsageCardHtml(t('usage.last5h'), data?.last5h, t('usage.last5hEmpty'), {
    featured: true,
    badge: t('usage.last5hBadge'),
  });

  const cardsHtml = [
    renderUsageCardHtml(t('usage.last24h'), data?.today),
    renderUsageCardHtml(t('usage.last7d'), data?.week),
    renderUsageCardHtml(t('usage.activeChat'), data?.currentConversation, t('usage.noChatSelected')),
    renderUsageCardHtml(t('usage.total'), data?.allTime),
  ].join('');

  const projects = Array.isArray(data?.byProject) ? data.byProject : [];
  const maxTokens = projects.reduce((max, p) => Math.max(max, Number(p.totalTokens) || 0), 0);

  let projectsHtml = `<div class="usage-project-sub">${escapeHtml(t('usage.byProjectEmpty'))}</div>`;
  if (projects.length > 0) {
    projectsHtml = projects
      .slice(0, 12)
      .map((p) => {
        const pct = maxTokens > 0 ? Math.max(3, Math.round(((Number(p.totalTokens) || 0) / maxTokens) * 100)) : 0;
        const cacheRate = calcCacheRate(p);
        const turns = Number(p.turns) || 0;
        const chats = Number(p.conversations) || 0;
        const subParts = [t('usage.turns', { count: turns })];
        if (chats > 0) subParts.push(t('usage.chats', { count: chats }));
        subParts.push(t('usage.cacheShort', { rate: cacheRate }));
        return `
          <div class="usage-project-row">
            <div class="usage-project-head">
              <span class="usage-project-name" title="${escapeHtml(p.project || '')}">${escapeHtml(p.project || t('common.other'))}</span>
              <span class="usage-project-val">${escapeHtml(formatTokenCount(p.totalTokens))}</span>
            </div>
            <div class="usage-bar-track">
              <div class="usage-bar-fill" style="width:${pct}%"></div>
            </div>
            <div class="usage-project-sub">${escapeHtml(subParts.join(' • '))}</div>
          </div>
        `;
      })
      .join('');
  }

  let updatedText = '';
  if (data?.updatedAt) {
    const dt = new Date(data.updatedAt);
    if (!Number.isNaN(dt.getTime())) {
      updatedText = t('usage.updated', {
        time: dt.toLocaleTimeString(getLocale(), { hour: '2-digit', minute: '2-digit' }),
      });
    }
  }

  el.usageModalBody.innerHTML = `
    ${rateLimitsHtml}
    ${last5hHtml}
    <div class="usage-grid">${cardsHtml}</div>
    <div class="usage-section">
      <div class="usage-section-title">${escapeHtml(t('usage.byProjectTitle'))}</div>
      <div class="usage-projects">${projectsHtml}</div>
    </div>
    <p class="usage-note">${t('usage.note', { updated: escapeHtml(updatedText) })}</p>
  `;
}

async function loadUsageStats() {
  if (!el.usageModalBody) return;
  el.usageModalBody.innerHTML = `<div class="usage-loading">${escapeHtml(t('usage.loading'))}</div>`;
  if (el.usageRefreshBtn) el.usageRefreshBtn.disabled = true;
  try {
    const convParam = state.activeConversationId
      ? `?conversationId=${encodeURIComponent(state.activeConversationId)}`
      : '';
    const data = await fetchJson(`/api/usage${convParam}`);
    renderUsageModalContent(data);
  } catch (err) {
    el.usageModalBody.innerHTML = `<div class="usage-error">${escapeHtml(t('usage.loadFailed', { message: err.message }))}</div>`;
  } finally {
    if (el.usageRefreshBtn) el.usageRefreshBtn.disabled = false;
  }
}

function openUsageModal() {
  if (!el.usageModal) return;
  closeSettings();
  el.usageModal.hidden = false;
  loadUsageStats();
}

function closeUsageModal() {
  if (!el.usageModal) return;
  el.usageModal.hidden = true;
}

/* ---------------- Desktop Handoff (Apple Universal Clipboard) ---------------- */

function hasActiveConversationMessages() {
  if (!state.activeConversationId) return false;
  if (
    state.activeConversation &&
    Array.isArray(state.activeConversation.messages) &&
    state.activeConversation.messages.length > 0
  ) {
    return true;
  }
  return Boolean(el.messageList && !el.messageList.hidden && el.messageList.querySelector('.msg'));
}

function updateHandoffButtonsVisibility() {
  const hasConv = Boolean(state.activeConversationId);
  const hasMsgs = hasActiveConversationMessages();
  if (el.desktopHandoffBtn) {
    el.desktopHandoffBtn.hidden = !hasConv;
  }
  if (el.settingsHandoffWrap) {
    el.settingsHandoffWrap.hidden = !hasMsgs;
  }
}

function copyTextFallbackSync(text, sourceTextarea = null) {
  if (!text) return false;
  try {
    if (sourceTextarea && sourceTextarea.isConnected && !sourceTextarea.disabled) {
      const prevReadOnly = sourceTextarea.readOnly;
      sourceTextarea.readOnly = false;
      sourceTextarea.focus();
      sourceTextarea.select();
      sourceTextarea.setSelectionRange(0, text.length);
      const ok = document.execCommand('copy');
      sourceTextarea.readOnly = prevReadOnly;
      return Boolean(ok);
    }

    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.top = '0';
    ta.style.left = '-9999px';
    ta.style.opacity = '0';
    ta.style.fontSize = '16px';
    document.body.appendChild(ta);
    ta.focus();
    ta.select();
    ta.setSelectionRange(0, text.length);
    const ok = document.execCommand('copy');
    ta.remove();
    return Boolean(ok);
  } catch {
    return false;
  }
}

async function copyTextReliable(text, { sourceTextarea = null } = {}) {
  if (!text) return false;
  if (
    window.isSecureContext &&
    navigator.clipboard &&
    typeof navigator.clipboard.writeText === 'function'
  ) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Fall through to execCommand fallback for iOS Safari / PWA quirks
    }
  }
  return copyTextFallbackSync(text, sourceTextarea);
}

function trimHandoffText(raw, maxLen = 450) {
  const clean = String(raw || '').replace(/\s+/g, ' ').trim();
  if (!clean) return '';
  if (clean.length <= maxLen) return clean;
  const sliced = clean.slice(0, Math.max(20, maxLen - 1));
  const lastSpace = sliced.lastIndexOf(' ');
  const cut = lastSpace > maxLen * 0.65 ? sliced.slice(0, lastSpace) : sliced;
  return `${cut.trimEnd()}…`;
}

function collectHandoffMediaPaths(conv) {
  const seen = new Set();
  const paths = [];
  const pushPath = (raw) => {
    if (!raw || typeof raw !== 'string') return;
    const resolved =
      extractPathFromApiMediaUrl(raw) ||
      extractLocalAllowedPath(raw) ||
      (raw.startsWith('/') ? raw.trim() : '');
    if (!resolved || seen.has(resolved)) return;
    seen.add(resolved);
    paths.push(resolved);
  };

  for (const item of collectConversationArtifacts(conv)) {
    pushPath(item.localPath || item.path || item.url || '');
  }

  for (const msg of conv?.messages || []) {
    for (const v of extractLocalVideoMedia(msg.content || '', msg.media || [])) {
      pushPath(v.localPath || v.url || '');
    }
  }

  return paths.slice(-10);
}

function getHandoffMessagesSource(conv) {
  if (conv && Array.isArray(conv.messages) && conv.messages.length > 0) {
    return conv.messages;
  }
  if (!el.messageList || el.messageList.hidden) return [];
  const fallback = [];
  for (const node of el.messageList.querySelectorAll('.msg')) {
    const isUser = node.classList.contains('msg-user');
    const textNode = isUser
      ? node.querySelector('.msg-user-text')
      : node.querySelector('.msg-assistant-body');
    const content = textNode ? textNode.textContent.trim() : '';
    if (content) {
      fallback.push({ role: isUser ? 'user' : 'assistant', content });
    }
  }
  return fallback;
}

function buildDesktopHandoffText() {
  const conv = state.activeConversation;
  const wsPath = getActiveWorkspacePath();
  const projectName = conv?.project || (wsPath ? basename(wsPath) : '') || t('common.notSpecified');
  const projectLine = wsPath
    ? `${t('handoff.docProject')}: ${projectName} (${wsPath})`
    : `${t('handoff.docProject')}: ${projectName}`;
  const title = (conv?.title || el.chatTitle?.textContent || t('drawer.untitledChat')).trim();

  const rawMessages = getHandoffMessagesSource(conv)
    .map((m) => {
      const role = m.role === 'user' ? t('handoff.docUser') : t('handoff.docAssistant');
      let body = String(m.content || '').trim();
      if (!body && Array.isArray(m.media) && m.media.length > 0) {
        const names = m.media.map((x) => x.name || basename(x.url || '') || t('common.media')).slice(0, 3);
        body = t('handoff.docMedia', { names: names.join(', ') });
      }
      return body ? { role, content: body } : null;
    })
    .filter(Boolean)
    .slice(-8);

  const gitLines = [];
  if (
    state.gitStatus &&
    state.gitStatus.isGitRepo &&
    (!wsPath || state.gitStatus.workspace === wsPath) &&
    Array.isArray(state.gitStatus.files) &&
    state.gitStatus.files.length > 0
  ) {
    const maxGit = 25;
    for (const f of state.gitStatus.files.slice(0, maxGit)) {
      const pill = getGitStatusPillInfo(f);
      if (f.path) {
        gitLines.push(`- ${pill.label} ${f.path}`);
      }
    }
    if (state.gitStatus.files.length > maxGit) {
      gitLines.push(t('handoff.docMoreFiles', { count: state.gitStatus.files.length - maxGit }));
    }
  }

  const mediaPaths = collectHandoffMediaPaths(conv);
  const footer = t('handoff.docFooter');

  const assemble = (msgs, perMsgLimit) => {
    const blocks = [
      `${t('handoff.docHeader')}\n${projectLine}\n${t('handoff.docChat')}: ${title}`,
    ];

    if (msgs.length > 0) {
      const summaryLines = msgs.map((m) => `- ${m.role}: ${trimHandoffText(m.content, perMsgLimit)}`);
      blocks.push(`${t('handoff.docSummaryTitle')}\n${summaryLines.join('\n')}`);
    }

    if (gitLines.length > 0) {
      blocks.push(`${t('handoff.docGitTitle')}\n${gitLines.join('\n')}`);
    }

    if (mediaPaths.length > 0) {
      blocks.push(
        `${t('handoff.docMediaTitle')}\n${mediaPaths.map((p) => `- ${p}`).join('\n')}`
      );
    }

    blocks.push(footer);
    return blocks.join('\n\n');
  };

  const MAX_TOTAL_CHARS = 4500;
  let perMsgLimit = 450;
  let msgs = rawMessages;
  let result = assemble(msgs, perMsgLimit);

  while (result.length > MAX_TOTAL_CHARS && perMsgLimit > 140) {
    perMsgLimit = Math.max(140, perMsgLimit - 60);
    result = assemble(msgs, perMsgLimit);
  }

  while (result.length > MAX_TOTAL_CHARS && msgs.length > 2) {
    msgs = msgs.slice(1);
    result = assemble(msgs, perMsgLimit);
  }

  if (result.length > MAX_TOTAL_CHARS) {
    const budget = Math.max(200, MAX_TOTAL_CHARS - footer.length - 4);
    result = `${result.slice(0, budget).trimEnd()}…\n\n${footer}`;
  }

  return result;
}

function updateHandoffCharCount() {
  if (!el.handoffCharCount || !el.handoffTextarea) return;
  const len = el.handoffTextarea.value.length;
  el.handoffCharCount.textContent = t('handoff.charCount', { count: len });
}

function setHandoffModalStatus(copied) {
  if (!el.handoffStatusBadge) return;
  el.handoffStatusBadge.classList.toggle('is-copied', Boolean(copied));
  el.handoffStatusBadge.classList.toggle('is-manual', !copied);
  el.handoffStatusBadge.textContent = copied
    ? t('handoff.badgeCopied')
    : t('handoff.badgeManual');
}

function openHandoffModal(text, { copied = false } = {}) {
  if (!el.handoffModal || !el.handoffTextarea) return;
  closeSettings();
  el.handoffTextarea.value = text;
  updateHandoffCharCount();
  setHandoffModalStatus(copied);
  if (el.handoffCopyBtn) {
    el.handoffCopyBtn.classList.remove('is-copied');
    el.handoffCopyBtn.textContent = copied ? t('handoff.copyAgain') : t('handoff.copyToClipboard');
  }
  el.handoffModal.hidden = false;
}

function closeHandoffModal() {
  if (!el.handoffModal) return;
  el.handoffModal.hidden = true;
}

let topbarHandoffResetTimer = null;

async function triggerDesktopHandoff({ openModal = false } = {}) {
  if (!state.activeConversationId) {
    showToast(t('handoff.openChatFirst'));
    return;
  }

  const text = buildDesktopHandoffText();
  // Attempt clipboard copy immediately inside user gesture for iOS Safari / PWA reliability
  const copied = await copyTextReliable(text);

  if (openModal) {
    openHandoffModal(text, { copied });
    if (copied) {
      showToast(t('handoff.copiedToast'));
    }
    return;
  }

  if (copied) {
    showToast(t('handoff.copiedToast'));
    if (el.desktopHandoffBtn) {
      el.desktopHandoffBtn.classList.add('is-copied');
      clearTimeout(topbarHandoffResetTimer);
      topbarHandoffResetTimer = setTimeout(() => {
        el.desktopHandoffBtn.classList.remove('is-copied');
      }, 1800);
    }
  } else {
    openHandoffModal(text, { copied: false });
  }
}

function renderSlashMenu(filter = '') {
  closeModelPicker();
  const q = filter.trim().toLowerCase();
  const matches = SLASH_COMMANDS.filter(
    (item) => !q || item.cmd.toLowerCase().startsWith(q)
  );
  if (matches.length === 0) {
    closeSlashMenu();
    return;
  }
  el.slashMenu.innerHTML = matches
    .map(
      (item) =>
        `<button type="button" class="slash-item" role="menuitem" data-slash-cmd="${escapeHtml(item.cmd)}">` +
          `<span class="slash-cmd">${escapeHtml(item.cmd)}</span>` +
          `<span class="slash-desc">${escapeHtml(t(item.descKey))}</span>` +
        `</button>`
    )
    .join('');
  el.slashMenu.hidden = false;
  state.slashMenuOpen = true;
  el.slashBtn.setAttribute('aria-expanded', 'true');
}

function closeSlashMenu() {
  if (!state.slashMenuOpen) return;
  state.slashMenuOpen = false;
  el.slashMenu.hidden = true;
  el.slashBtn.setAttribute('aria-expanded', 'false');
}

function toggleSlashMenu() {
  if (state.slashMenuOpen) {
    closeSlashMenu();
  } else {
    renderSlashMenu('');
  }
}

function insertSlashCommand(cmd) {
  const current = el.promptInput.value;
  if (/^\/[^\s]*$/.test(current.trim())) {
    el.promptInput.value = `${cmd} `;
  } else if (current.trim().length === 0) {
    el.promptInput.value = `${cmd} `;
  } else {
    el.promptInput.value = `${cmd} ${current.replace(/^\s+/, '')}`;
  }
  closeSlashMenu();
  autoResizeInput();
  updateSendButtonState();
  el.promptInput.focus();
  const len = el.promptInput.value.length;
  el.promptInput.setSelectionRange(len, len);
}

/* ---------------- 6. Antigravity 4-Tab Right Panel ---------------- */

function formatShortWorkspacePath(ws) {
  if (!ws) return t('panel.noActiveProject');
  const normalized = normalizeWorkspacePath(ws);
  return normalized.replace(/^\/Users\/[^/]+/, '~');
}

function updateRightPanelHeader() {
  const ws = getActiveWorkspacePath();
  renderRightPanelWorkspaceSelect();
  el.terminalCwd.textContent = ws ? formatShortWorkspacePath(ws) : '~/projects/apps/...';
  el.terminalCwd.title = ws || '';
}

function syncRightPanelForWorkspace() {
  const ws = getActiveWorkspacePath();
  updateRightPanelHeader();
  refreshGitStatus({ renderSheet: state.rightPanelOpen && state.rightPanelTab === 'git' });

  if (ws !== state.filesWorkspace) {
    state.filesWorkspace = ws;
    state.filesPath = '';
    state.filesEntries = [];
    state.filesError = '';
    if (state.rightPanelOpen && state.rightPanelTab === 'files') {
      loadFiles('', { force: true });
    } else {
      renderFilesTab();
    }
  }

  if (ws !== state.projectMediaWorkspace) {
    state.projectMediaWorkspace = ws;
    state.projectMediaItems = [];
    state.projectMediaError = '';
    updateRightPanelBadges();
    if (state.rightPanelOpen && state.rightPanelTab === 'media') {
      loadProjectMedia({ force: true });
    } else {
      renderProjectMediaSection();
    }
  }
}

function switchRightPanelTab(tabName) {
  const next = VALID_PANEL_TABS.has(tabName) ? tabName : 'files';
  state.rightPanelTab = next;
  localStorage.setItem(STORAGE_KEYS.rightPanelTab, next);

  const tabButtons = el.rightPanelTabs.querySelectorAll('.panel-tab');
  for (const btn of tabButtons) {
    const active = btn.dataset.panelTab === next;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-selected', String(active));
  }

  el.panelPaneFiles.hidden = next !== 'files';
  el.panelPaneMedia.hidden = next !== 'media';
  el.panelPaneGit.hidden = next !== 'git';
  el.panelPaneTerminal.hidden = next !== 'terminal';

  updateRightPanelHeader();

  if (next === 'files') {
    const ws = getActiveWorkspacePath();
    if (ws && (state.filesWorkspace !== ws || state.filesEntries.length === 0)) {
      loadFiles(state.filesWorkspace === ws ? state.filesPath : '', { force: true });
    } else {
      renderFilesTab();
    }
  } else if (next === 'media') {
    const ws = getActiveWorkspacePath();
    renderArtifactsSheet(state.activeConversation);
    if (ws && (state.projectMediaWorkspace !== ws || state.projectMediaItems.length === 0)) {
      loadProjectMedia({ force: true });
    } else {
      renderProjectMediaSection();
    }
  } else if (next === 'git') {
    renderGitSheet();
    refreshGitStatus({ renderSheet: true });
  } else if (next === 'terminal') {
    resumeTerminalIfNeeded();
    renderTerminalChips();
    requestAnimationFrame(() => {
      el.terminalOutput.scrollTop = el.terminalOutput.scrollHeight;
    });
  }
}

/* --- Tab 1: Files Browser --- */

function getFileEntryIcon(entry) {
  if (entry.isDir || entry.kind === 'dir') return '📁';
  switch (entry.kind) {
    case 'video':
      return '🎬';
    case 'image':
      return '🖼️';
    case 'markdown':
      return '📝';
    case 'html':
      return '🌐';
    case 'code':
      return '💻';
    default:
      return '📄';
  }
}

function renderFilesBreadcrumb(wsName, relPath) {
  const parts = relPath ? relPath.split('/').filter(Boolean) : [];
  el.filesUpBtn.disabled = parts.length === 0;

  if (!wsName) {
    el.filesBreadcrumb.innerHTML = `<span class="panel-subbar-text">${escapeHtml(t('files.noProjectSelected'))}</span>`;
    return;
  }

  const crumbs = [];
  crumbs.push(
    `<button type="button" class="crumb-btn${parts.length === 0 ? ' current' : ''}" data-files-path="">${escapeHtml(wsName)}</button>`
  );

  let acc = '';
  parts.forEach((seg, idx) => {
    acc = acc ? `${acc}/${seg}` : seg;
    const isCurrent = idx === parts.length - 1;
    crumbs.push('<span class="crumb-sep" aria-hidden="true">/</span>');
    crumbs.push(
      `<button type="button" class="crumb-btn${isCurrent ? ' current' : ''}" data-files-path="${escapeHtml(acc)}">${escapeHtml(seg)}</button>`
    );
  });

  el.filesBreadcrumb.innerHTML = crumbs.join('');
  el.filesBreadcrumb.scrollLeft = el.filesBreadcrumb.scrollWidth;
}

function renderFilesTab() {
  const ws = getActiveWorkspacePath();
  if (!ws) {
    renderFilesBreadcrumb('', '');
    el.filesContent.innerHTML = `<div class="empty-artifacts">${escapeHtml(t('files.selectProject'))}</div>`;
    return;
  }

  renderFilesBreadcrumb(basename(ws), state.filesPath);

  if (state.filesLoading) {
    el.filesContent.innerHTML = `<div class="empty-artifacts">${escapeHtml(t('files.loading'))}</div>`;
    return;
  }

  if (state.filesError) {
    el.filesContent.innerHTML = `<div class="error-banner">${escapeHtml(state.filesError)}</div>`;
    return;
  }

  if (!Array.isArray(state.filesEntries) || state.filesEntries.length === 0) {
    el.filesContent.innerHTML = `<div class="empty-artifacts">${escapeHtml(t('files.emptyFolder'))}</div>`;
    return;
  }

  const rowsHtml = state.filesEntries
    .map((entry, idx) => {
      const icon = getFileEntryIcon(entry);
      const name = escapeHtml(entry.name || '');
      const meta = entry.isDir
        ? t('common.folder')
        : [entry.kind && entry.kind !== 'file' ? entry.kind.toUpperCase() : '', formatBytes(entry.size)]
            .filter(Boolean)
            .join(' • ');
      const chevron = entry.isDir
        ? `<svg class="file-entry-chevron" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"><path d="M9 6l6 6-6 6"/></svg>`
        : '';
      return (
        `<button type="button" class="file-entry-row" data-file-idx="${idx}">` +
          `<span class="file-entry-icon" aria-hidden="true">${icon}</span>` +
          `<span class="file-entry-info">` +
            `<span class="file-entry-name">${name}</span>` +
            (meta ? `<span class="file-entry-meta">${escapeHtml(meta)}</span>` : '') +
          `</span>` +
          chevron +
        `</button>`
      );
    })
    .join('');

  el.filesContent.innerHTML = `<div class="file-entry-list">${rowsHtml}</div>`;
}

async function loadFiles(relPath = state.filesPath, { force = false } = {}) {
  const ws = getActiveWorkspacePath();
  if (!ws) {
    state.filesWorkspace = '';
    state.filesPath = '';
    state.filesEntries = [];
    state.filesError = '';
    renderFilesTab();
    return;
  }

  const targetPath = typeof relPath === 'string' ? relPath : '';
  if (!force && state.filesWorkspace === ws && state.filesPath === targetPath && state.filesEntries.length > 0) {
    renderFilesTab();
    return;
  }

  state.filesWorkspace = ws;
  state.filesPath = targetPath;
  state.filesLoading = true;
  state.filesError = '';
  renderFilesTab();

  try {
    const params = new URLSearchParams({ workspace: ws });
    if (targetPath) params.set('path', targetPath);
    const data = await fetchJson(`/api/files?${params.toString()}`);
    if (getActiveWorkspacePath() !== ws || state.filesPath !== targetPath) return;
    state.filesEntries = Array.isArray(data?.entries) ? data.entries : [];
    state.filesError = '';
  } catch (err) {
    if (getActiveWorkspacePath() !== ws || state.filesPath !== targetPath) return;
    state.filesEntries = [];
    state.filesError = err.message || t('files.loadFailed');
  } finally {
    if (getActiveWorkspacePath() === ws && state.filesPath === targetPath) {
      state.filesLoading = false;
      renderFilesTab();
    }
  }
}

function navigateFilesUp() {
  if (!state.filesPath) return;
  const parts = state.filesPath.split('/').filter(Boolean);
  parts.pop();
  loadFiles(parts.join('/'), { force: true });
}

function handleFileEntryClick(entry) {
  if (!entry) return;
  if (entry.isDir || entry.kind === 'dir') {
    loadFiles(entry.path || '', { force: true });
    return;
  }
  const safeUrl = sanitizeUrl(entry.url || '');
  if (entry.kind === 'video') {
    openVideoModal(safeUrl, entry.name || t('common.video'));
    return;
  }
  if (entry.kind === 'image') {
    openLightbox(safeUrl, entry.name || t('common.image'));
    return;
  }
  const ws = getActiveWorkspacePath();
  if (ws && entry.path) {
    openProjectFileModal(ws, entry);
  }
}

/* --- Tab 2: Project Media --- */

function updateMediaSummaryText() {
  const ws = getActiveWorkspacePath();
  const chatN = state.artifactsCount;
  const projN = state.projectMediaItems.length;
  const wsLabel = ws ? basename(ws) : t('media.noProject');
  el.mediaSummaryText.textContent = t('media.summaryCounts', { ws: wsLabel, chat: chatN, proj: projN });
}

function renderProjectMediaSection() {
  const ws = getActiveWorkspacePath();
  el.projectMediaCount.textContent = String(state.projectMediaItems.length);
  updateMediaSummaryText();

  if (!ws) {
    el.projectMediaContent.innerHTML = `<div class="empty-artifacts-sm">${escapeHtml(t('media.projectMediaSelect'))}</div>`;
    return;
  }

  if (state.projectMediaLoading) {
    el.projectMediaContent.innerHTML = `<div class="empty-artifacts-sm">${escapeHtml(t('media.projectMediaScanning'))}</div>`;
    return;
  }

  if (state.projectMediaError) {
    el.projectMediaContent.innerHTML = `<div class="error-banner">${escapeHtml(state.projectMediaError)}</div>`;
    return;
  }

  const items = state.projectMediaItems;
  if (!Array.isArray(items) || items.length === 0) {
    el.projectMediaContent.innerHTML = `<div class="empty-artifacts-sm">${escapeHtml(t('media.projectMediaEmpty'))}</div>`;
    return;
  }

  const videos = items.filter((i) => i.kind === 'video' || String(i.mimeType || '').startsWith('video/'));
  const images = items.filter((i) => i.kind === 'image' || String(i.mimeType || '').startsWith('image/'));
  const blocks = [];

  if (videos.length > 0) {
    blocks.push(
      `<div>` +
        `<h4 class="artifact-section-title">${escapeHtml(t('media.videosSection', { count: videos.length }))}</h4>` +
        `<div class="media-grid">${videos
          .map((v) => {
            const safeUrl = escapeHtml(sanitizeUrl(v.url));
            const safeName = escapeHtml(v.name || t('common.video'));
            const sub = [v.relPath && v.relPath !== v.name ? v.relPath : '', formatBytes(v.size)]
              .filter(Boolean)
              .join(' • ');
            return (
              `<div class="media-card">` +
                `<video controls playsinline preload="metadata" src="${safeUrl}"></video>` +
                `<div class="media-card-footer">` +
                  `<div class="media-caption" title="${escapeHtml(v.relPath || v.name || '')}">${safeName}${sub ? ` • ${escapeHtml(sub)}` : ''}</div>` +
                  `<div class="media-card-actions">` +
                    `<button type="button" class="media-action-btn" data-video-src="${safeUrl}" data-video-title="${safeName}">${escapeHtml(t('common.expand'))}</button>` +
                    `<a class="media-download-link" href="${safeUrl}" download="${safeName}" data-media-download="true" data-download-name="${safeName}">${escapeHtml(t('common.download'))}</a>` +
                  `</div>` +
                `</div>` +
              `</div>`
            );
          })
          .join('')}</div>` +
      `</div>`
    );
  }

  if (images.length > 0) {
    blocks.push(
      `<div>` +
        `<h4 class="artifact-section-title">${escapeHtml(t('media.imagesSection', { count: images.length }))}</h4>` +
        `<div class="media-grid">${images
          .map((img) => {
            const safeUrl = escapeHtml(sanitizeUrl(img.url));
            const safeName = escapeHtml(img.name || t('common.image'));
            const caption = [img.relPath || img.name, formatBytes(img.size)].filter(Boolean).join(' • ');
            return (
              `<div class="media-card">` +
                `<img src="${safeUrl}" alt="${safeName}" loading="lazy" data-lightbox-src="${safeUrl}" data-lightbox-title="${safeName}">` +
                `<div class="media-caption" title="${escapeHtml(img.relPath || '')}">${escapeHtml(caption)}</div>` +
              `</div>`
            );
          })
          .join('')}</div>` +
      `</div>`
    );
  }

  el.projectMediaContent.innerHTML = blocks.join('');
}

async function loadProjectMedia({ force = false } = {}) {
  const ws = getActiveWorkspacePath();
  if (!ws) {
    state.projectMediaWorkspace = '';
    state.projectMediaItems = [];
    state.projectMediaError = '';
    updateRightPanelBadges();
    renderProjectMediaSection();
    return;
  }

  if (!force && state.projectMediaWorkspace === ws && state.projectMediaItems.length > 0) {
    renderProjectMediaSection();
    return;
  }

  state.projectMediaWorkspace = ws;
  state.projectMediaLoading = true;
  state.projectMediaError = '';
  renderProjectMediaSection();

  try {
    const data = await fetchJson(`/api/project-media?workspace=${encodeURIComponent(ws)}`);
    if (getActiveWorkspacePath() !== ws) return;
    state.projectMediaItems = Array.isArray(data?.items) ? data.items : [];
    state.projectMediaError = '';
  } catch (err) {
    if (getActiveWorkspacePath() !== ws) return;
    state.projectMediaItems = [];
    state.projectMediaError = err.message || t('media.projectMediaFailed');
  } finally {
    if (getActiveWorkspacePath() === ws) {
      state.projectMediaLoading = false;
      updateRightPanelBadges();
      renderProjectMediaSection();
    }
  }
}

/* --- Tab 4: Project Terminal --- */

function setTerminalExitBadge(mode, text) {
  if (!text) {
    el.terminalExitBadge.hidden = true;
    el.terminalExitBadge.textContent = '';
    el.terminalExitBadge.className = 'terminal-exit-badge';
    return;
  }
  el.terminalExitBadge.hidden = false;
  el.terminalExitBadge.textContent = text;
  el.terminalExitBadge.className = `terminal-exit-badge ${mode}`;
}

function stripTerminalAnsi(text) {
  if (!text) return '';
  return String(text)
    .replace(/\r\n/g, '\n')
    .replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g, '')
    .replace(/\x1b\[[0-9;?]*[ -/]*[@-~]/g, '')
    .replace(/\x1b[@-Z\\-_]/g, '')
    .replace(/\r/g, '\n');
}

function setTerminalRunningUI(running) {
  state.terminalRunning = running;
  el.terminalRunBtn.hidden = false;
  el.terminalRunBtn.disabled = false;
  el.terminalRunBtn.textContent = running ? t('common.send') : t('common.run');
  el.terminalRunBtn.classList.toggle('is-stdin', running);
  el.terminalInput.classList.toggle('is-stdin', running);
  el.terminalInput.placeholder = running ? t('terminal.stdinPlaceholder') : t('terminal.inputPlaceholder');
  el.terminalStopBtn.hidden = !running;
  el.terminalStopBtn.disabled = !running;
  renderTerminalChips();
}

function appendTerminalNode(text, cls = '') {
  if (!state.terminalHasOutput) {
    el.terminalOutput.innerHTML = '';
    state.terminalHasOutput = true;
  }
  if (cls) {
    const span = document.createElement('span');
    span.className = cls;
    span.textContent = text;
    el.terminalOutput.appendChild(span);
  } else {
    el.terminalOutput.appendChild(document.createTextNode(text));
  }
  el.terminalOutput.scrollTop = el.terminalOutput.scrollHeight;
}

function clearTerminalOutput() {
  state.terminalHasOutput = false;
  el.terminalOutput.innerHTML = `<span class="term-muted">${escapeHtml(t('terminal.outputCleared'))}</span>`;
  if (!state.terminalRunning) {
    setTerminalExitBadge('', '');
  }
}

function pushTerminalHistory(cmd) {
  const clean = cmd.trim();
  if (!clean) return;
  state.terminalHistory = [clean, ...state.terminalHistory.filter((c) => c !== clean)].slice(0, 20);
  state.terminalHistoryIndex = -1;
  saveTerminalHistory(state.terminalHistory);
  renderTerminalChips();
}

function renderTerminalChips() {
  if (state.terminalRunning) {
    el.terminalQuickChips.innerHTML = [
      `<button type="button" class="term-chip term-chip-stdin" data-term-stdin="enter" title="${escapeHtml(t('terminal.chipEnterTitle'))}">Enter ↵</button>`,
      `<button type="button" class="term-chip term-chip-stdin" data-term-stdin="y" title="${escapeHtml(t('terminal.chipYTitle'))}">y</button>`,
      `<button type="button" class="term-chip term-chip-stdin" data-term-stdin="n" title="${escapeHtml(t('terminal.chipNTitle'))}">n</button>`,
      `<button type="button" class="term-chip term-chip-stdin" data-term-stdin="up" title="${escapeHtml(t('terminal.chipUpTitle'))}">↑</button>`,
      `<button type="button" class="term-chip term-chip-stdin" data-term-stdin="down" title="${escapeHtml(t('terminal.chipDownTitle'))}">↓</button>`,
      `<button type="button" class="term-chip term-chip-danger" data-term-stdin="ctrlc" title="${escapeHtml(t('terminal.chipCtrlCTitle'))}">Ctrl+C</button>`,
      `<button type="button" class="term-chip term-chip-stdin" data-term-stdin="ctrld" title="${escapeHtml(t('terminal.chipCtrlDTitle'))}">Ctrl+D</button>`,
    ].join('');
    return;
  }

  const seen = new Set();
  const chips = [];

  for (const cmd of DEFAULT_TERMINAL_CHIPS) {
    seen.add(cmd);
    chips.push(
      `<button type="button" class="term-chip" data-term-cmd="${escapeHtml(cmd)}">${escapeHtml(cmd)}</button>`
    );
  }

  let recentCount = 0;
  for (const cmd of state.terminalHistory) {
    if (seen.has(cmd)) continue;
    seen.add(cmd);
    chips.push(
      `<button type="button" class="term-chip term-chip-recent" data-term-cmd="${escapeHtml(cmd)}" title="${escapeHtml(t('terminal.chipRecentTitle'))}">${escapeHtml(cmd)}</button>`
    );
    recentCount++;
    if (recentCount >= 6) break;
  }

  el.terminalQuickChips.innerHTML = chips.join('');
}

async function sendTerminalInput(input, { newline = true } = {}) {
  const runId = state.terminalRunId;
  if (!state.terminalRunning || !runId) {
    showToast(t('terminal.noRunningCmd'));
    return false;
  }
  try {
    const res = await fetch('/api/terminal/input', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ runId, input: String(input ?? ''), newline }),
    });
    if (!res.ok) {
      let msg = t('terminal.stdinFailed');
      try {
        const errBody = await res.json();
        if (errBody?.error) msg = errBody.error;
      } catch {
        // ignore
      }
      showToast(msg);
      return false;
    }
    // In non-PTY pipe fallback mode, echo input locally so the user sees what was sent.
    if (!state.terminalIsPTY && (input || newline)) {
      appendTerminalNode(`${input}${newline ? '\n' : ''}`, 'term-muted');
    }
    return true;
  } catch {
    showToast(t('terminal.stdinError'));
    return false;
  }
}

const TERMINAL_SESSION_STORAGE_KEY = 'zerog_active_terminal_session';

function saveActiveTerminalSession() {
  if (!state.terminalRunId) return;
  try {
    sessionStorage.setItem(
      TERMINAL_SESSION_STORAGE_KEY,
      JSON.stringify({
        runId: state.terminalRunId,
        workspace: state.terminalWorkspace || getActiveWorkspacePath() || '',
        command: state.terminalCommand || '',
        pty: Boolean(state.terminalIsPTY),
        offset: Number(state.terminalOffset) || 0,
      })
    );
  } catch {
    // ignore storage quota errors
  }
}

function loadActiveTerminalSession() {
  try {
    const raw = sessionStorage.getItem(TERMINAL_SESSION_STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed.runId !== 'string' || !parsed.runId) return null;
    return parsed;
  } catch {
    return null;
  }
}

function clearActiveTerminalSession() {
  try {
    sessionStorage.removeItem(TERMINAL_SESSION_STORAGE_KEY);
  } catch {
    // ignore
  }
}

function finishTerminalSessionUI() {
  state.terminalAbortController = null;
  state.terminalStreamAttached = false;
  state.terminalRunId = '';
  state.terminalIsPTY = false;
  state.terminalOffset = 0;
  state.terminalCommand = '';
  state.terminalWorkspace = '';
  clearActiveTerminalSession();
  setTerminalRunningUI(false);
}

async function consumeTerminalSSE(response) {
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let receivedDone = false;

  const handleBlock = (block) => {
    let eventName = 'message';
    const dataLines = [];
    for (const rawLine of block.split('\n')) {
      const line = rawLine.replace(/\r$/, '');
      if (!line || line.startsWith(':')) continue;
      if (line.startsWith('event:')) {
        eventName = line.slice(6).trim();
      } else if (line.startsWith('data:')) {
        dataLines.push(line.slice(5).trimStart());
      }
    }
    if (dataLines.length === 0) return;

    let data;
    try {
      data = JSON.parse(dataLines.join('\n'));
    } catch {
      data = { chunk: dataLines.join('\n') };
    }

    if (eventName === 'init') {
      if (data?.runId) state.terminalRunId = data.runId;
      if (data?.workspace) state.terminalWorkspace = data.workspace;
      if (data?.command) state.terminalCommand = data.command;
      state.terminalIsPTY = Boolean(data?.pty);
      if (typeof data?.offset === 'number' && data.offset > (state.terminalOffset || 0)) {
        state.terminalOffset = data.offset;
      }
      saveActiveTerminalSession();
    } else if (eventName === 'output') {
      if (typeof data?.offset === 'number' && data.offset >= (state.terminalOffset || 0)) {
        state.terminalOffset = data.offset;
        saveActiveTerminalSession();
      }
      if (typeof data?.chunk === 'string' && data.chunk.length > 0) {
        const clean = stripTerminalAnsi(data.chunk);
        if (clean.length > 0) appendTerminalNode(clean);
      }
    } else if (eventName === 'done') {
      receivedDone = true;
      if (typeof data?.offset === 'number') {
        state.terminalOffset = data.offset;
      }
      const code = typeof data?.exitCode === 'number' ? data.exitCode : 0;
      setTerminalExitBadge(code === 0 ? 'is-ok' : 'is-err', `exit ${code}`);
      appendTerminalNode(`\n[exit ${code}]\n`, code === 0 ? 'term-done-line' : 'term-err-line');
    } else if (eventName === 'error') {
      const msg = data?.message || t('terminal.error');
      setTerminalExitBadge('is-err', t('terminal.badgeError'));
      appendTerminalNode(`\n${t('terminal.errorPrefix')} ${msg}\n`, 'term-err-line');
    }
  };

  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    let sepIdx;
    while ((sepIdx = buffer.indexOf('\n\n')) !== -1) {
      const block = buffer.slice(0, sepIdx);
      buffer = buffer.slice(sepIdx + 2);
      if (block.trim()) handleBlock(block);
    }
  }
  if (buffer.trim()) handleBlock(buffer);
  return { receivedDone };
}

function scheduleTerminalReconnect() {
  if (state.terminalReconnectTimer) return;
  if (!state.terminalRunning || !state.terminalRunId || state.terminalStoppedByUser) return;
  if (document.visibilityState === 'hidden') return;
  state.terminalReconnectTimer = setTimeout(() => {
    state.terminalReconnectTimer = null;
    resumeTerminalIfNeeded();
  }, 1200);
}

async function attachTerminalStream(runId, offset = 0) {
  if (!runId || state.terminalStreamAttached) return;

  const controller = new AbortController();
  state.terminalAbortController = controller;
  state.terminalStreamAttached = true;
  state.terminalStoppedByUser = false;

  let receivedDone = false;
  let fatalNotFound = false;

  try {
    const url = `/api/terminal/stream?runId=${encodeURIComponent(runId)}&offset=${encodeURIComponent(String(Math.max(0, Number(offset) || 0)))}`;
    const response = await fetch(url, {
      method: 'GET',
      headers: { Accept: 'text/event-stream' },
      signal: controller.signal,
    });

    if (response.status === 404) {
      fatalNotFound = true;
      return;
    }
    if (!response.ok || !response.body) {
      throw new Error(t('terminal.reconnectFailed', { status: response.status }));
    }

    const result = await consumeTerminalSSE(response);
    receivedDone = result.receivedDone;
  } catch (err) {
    if (err.name === 'AbortError' && state.terminalStoppedByUser) {
      return;
    }
    // Network drop during iOS app switch: keep stdin UI alive and reconnect on foreground!
  } finally {
    state.terminalAbortController = null;
    state.terminalStreamAttached = false;
    if (receivedDone || fatalNotFound || state.terminalStoppedByUser) {
      if (fatalNotFound && !state.terminalStoppedByUser) {
        setTerminalExitBadge('is-ok', t('terminal.badgeDone'));
      }
      if (!state.terminalStoppedByUser) {
        finishTerminalSessionUI();
      }
    } else if (state.terminalRunning && state.terminalRunId) {
      scheduleTerminalReconnect();
    }
  }
}

async function resumeTerminalIfNeeded() {
  if (state.terminalStreamAttached) return;

  // Case 1: We already have a running terminal in memory whose SSE dropped while backgrounded.
  if (state.terminalRunning && state.terminalRunId && !state.terminalStoppedByUser) {
    attachTerminalStream(state.terminalRunId, state.terminalOffset || 0);
    return;
  }

  // Case 2: Page reloaded or tab switched — ask backend for active/saved session.
  const saved = loadActiveTerminalSession();
  const ws = getActiveWorkspacePath() || saved?.workspace || '';
  const params = new URLSearchParams();
  if (saved?.runId) params.set('runId', saved.runId);
  if (ws) params.set('workspace', ws);

  try {
    const res = await fetch(`/api/terminal/active?${params.toString()}`);
    if (!res.ok) return;
    const data = await res.json();
    if (!data?.found || !data?.runId) {
      if (saved) clearActiveTerminalSession();
      return;
    }

    const isSameSaved = saved && saved.runId === data.runId;
    const startOffset = isSameSaved && state.terminalHasOutput ? (Number(saved.offset) || 0) : 0;

    if (data.active) {
      state.terminalRunId = data.runId;
      state.terminalWorkspace = data.workspace || ws;
      state.terminalCommand = data.command || '';
      state.terminalIsPTY = Boolean(data.pty);
      state.terminalOffset = startOffset;
      state.terminalStoppedByUser = false;
      if (!state.terminalHasOutput && data.command) {
        appendTerminalNode(`$ ${data.command}\n`, 'term-cmd-line');
      }
      setTerminalRunningUI(true);
      setTerminalExitBadge('is-running', t('terminal.badgeRunning'));
      saveActiveTerminalSession();
      attachTerminalStream(data.runId, startOffset);
    } else if (isSameSaved) {
      // Finished while user was away — flush remaining output + exit code once.
      state.terminalRunId = data.runId;
      state.terminalOffset = startOffset;
      state.terminalStoppedByUser = false;
      attachTerminalStream(data.runId, startOffset);
    }
  } catch {
    // ignore transient offline errors; will retry on next foreground event
  }
}

async function stopTerminalCommand() {
  const runId = state.terminalRunId;
  state.terminalStoppedByUser = true;
  if (state.terminalReconnectTimer) {
    clearTimeout(state.terminalReconnectTimer);
    state.terminalReconnectTimer = null;
  }
  if (state.terminalAbortController) {
    state.terminalAbortController.abort();
    state.terminalAbortController = null;
  }
  if (runId) {
    try {
      await fetch('/api/terminal/stop', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ runId }),
      });
    } catch {
      // ignore
    }
  }
  finishTerminalSessionUI();
  setTerminalExitBadge('is-err', t('terminal.badgeStopped'));
  appendTerminalNode(t('terminal.stoppedLog'), 'term-err-line');
}

async function runTerminalCommand(rawCommand) {
  if (state.terminalRunning) {
    showToast(t('terminal.stopFirst'));
    return;
  }
  const ws = getActiveWorkspacePath();
  if (!ws) {
    showToast(t('terminal.selectProjectFirst'));
    return;
  }

  const command = String(rawCommand ?? el.terminalInput.value).trim();
  if (!command) return;

  el.terminalInput.value = '';
  pushTerminalHistory(command);

  const prefix = state.terminalHasOutput ? '\n' : '';
  appendTerminalNode(`${prefix}$ ${command}\n`, 'term-cmd-line');

  const controller = new AbortController();
  state.terminalAbortController = controller;
  state.terminalStreamAttached = true;
  state.terminalStoppedByUser = false;
  state.terminalRunId = '';
  state.terminalOffset = 0;
  state.terminalCommand = command;
  state.terminalWorkspace = ws;
  setTerminalRunningUI(true);
  setTerminalExitBadge('is-running', t('terminal.badgeRunning'));

  let receivedDone = false;
  let startupError = false;

  try {
    const response = await fetch('/api/terminal/run', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'text/event-stream',
      },
      body: JSON.stringify({ workspace: ws, command }),
      signal: controller.signal,
    });

    if (!response.ok || !response.body) {
      startupError = true;
      let msg = t('terminal.startFailed', { status: response.status });
      try {
        const errBody = await response.json();
        if (errBody?.error || errBody?.message) msg = errBody.error || errBody.message;
      } catch {
        // ignore
      }
      throw new Error(msg);
    }

    const result = await consumeTerminalSSE(response);
    receivedDone = result.receivedDone;
  } catch (err) {
    if (err.name === 'AbortError' && state.terminalStoppedByUser) {
      return;
    }
    if (startupError || !state.terminalRunId) {
      setTerminalExitBadge('is-err', t('terminal.badgeError'));
      appendTerminalNode(`\n${t('terminal.errorPrefix')} ${err.message || t('common.connectionLost')}\n`, 'term-err-line');
    }
    // If we already have a runId and the stream dropped (e.g. iOS app switch),
    // keep the interactive input UI open and reconnect automatically!
  } finally {
    state.terminalAbortController = null;
    state.terminalStreamAttached = false;
    if (receivedDone || startupError || !state.terminalRunId) {
      if (!state.terminalStoppedByUser) {
        finishTerminalSessionUI();
      }
    } else if (!state.terminalStoppedByUser) {
      scheduleTerminalReconnect();
    }
  }
}

/* ---------------- Drawers, Popovers & Modals ---------------- */

function openDrawer() {
  closeSettings();
  closeRightPanel();
  state.drawerOpen = true;
  el.drawerBackdrop.hidden = false;
  requestAnimationFrame(() => {
    el.drawerBackdrop.classList.add('open');
    el.drawer.classList.add('open');
  });
}

function closeDrawer() {
  state.drawerOpen = false;
  el.drawer.classList.remove('open');
  el.drawerBackdrop.classList.remove('open');
  setTimeout(() => {
    if (!state.drawerOpen) el.drawerBackdrop.hidden = true;
  }, 240);
}

function openRightPanel(tabName) {
  closeSettings();
  closeDrawer();
  state.rightPanelOpen = true;
  el.rightPanelBtn.setAttribute('aria-expanded', 'true');
  el.rightPanelBackdrop.hidden = false;
  switchRightPanelTab(tabName || state.rightPanelTab);
  requestAnimationFrame(() => {
    el.rightPanelBackdrop.classList.add('open');
    el.rightPanel.classList.add('open');
  });
}

function closeRightPanel() {
  state.rightPanelOpen = false;
  el.rightPanelBtn.setAttribute('aria-expanded', 'false');
  el.rightPanel.classList.remove('open');
  el.rightPanelBackdrop.classList.remove('open');
  setTimeout(() => {
    if (!state.rightPanelOpen) el.rightPanelBackdrop.hidden = true;
  }, 260);
}

function toggleRightPanel() {
  if (state.rightPanelOpen) {
    closeRightPanel();
  } else {
    openRightPanel();
  }
}

function openSettings() {
  if (state.settingsOpen) return;
  updateHandoffButtonsVisibility();
  state.settingsOpen = true;
  el.settingsPopover.hidden = false;
  el.settingsBtn.setAttribute('aria-expanded', 'true');
}

function toggleSettings() {
  if (state.settingsOpen) {
    closeSettings();
  } else {
    openSettings();
  }
}

function closeSettings() {
  if (!state.settingsOpen) return;
  state.settingsOpen = false;
  el.settingsPopover.hidden = true;
  el.settingsBtn.setAttribute('aria-expanded', 'false');
}

function openLightbox(src, title) {
  const safeSrc = sanitizeUrl(src);
  if (!safeSrc || safeSrc === '#') {
    showToast(t('modal.imageOpenFailed'));
    return;
  }
  el.lightboxImg.src = safeSrc;
  el.lightboxImg.alt = title || t('common.image');
  el.lightboxTitle.textContent = title || t('common.image');
  el.lightboxDownload.href = safeSrc;
  el.lightboxDownload.setAttribute('download', title || 'image.png');
  el.lightboxDownload.dataset.downloadName = title || 'image.png';
  el.lightbox.hidden = false;
}

function closeLightbox() {
  el.lightbox.hidden = true;
  el.lightboxImg.src = '';
}

function openVideoModal(src, title) {
  const safeSrc = sanitizeUrl(src);
  if (!safeSrc || safeSrc === '#') {
    showToast(t('modal.videoOpenFailed'));
    return;
  }
  el.videoModalTitle.textContent = title || t('common.video');
  el.videoModalDownload.href = safeSrc;
  el.videoModalDownload.setAttribute('download', title || 'video.mp4');
  el.videoModalDownload.dataset.downloadName = title || 'video.mp4';
  el.videoModalPlayer.src = safeSrc;
  el.videoModal.hidden = false;
}

let activeMediaDownload = false;

async function downloadMediaInPlace(rawUrl, preferredName) {
  const safeUrl = sanitizeUrl(rawUrl);
  if (!safeUrl || safeUrl === '#') {
    showToast(t('modal.downloadMissing'));
    return;
  }
  if (activeMediaDownload) {
    showToast(t('modal.downloadInProgress'));
    return;
  }
  activeMediaDownload = true;
  const fallbackName =
    (preferredName && String(preferredName).trim()) ||
    basename(extractPathFromApiMediaUrl(safeUrl) || safeUrl.split('?')[0]) ||
    'file';
  showToast(t('modal.downloadPreparing', { name: fallbackName }));

  try {
    const res = await fetch(safeUrl, { credentials: 'same-origin' });
    if (!res.ok) {
      throw new Error(`HTTP ${res.status}`);
    }
    const blob = await res.blob();
    const mimeType = blob.type || 'application/octet-stream';

    // Native iOS/mobile Share Sheet keeps user inside ZeroG PWA
    if (typeof navigator.share === 'function' && typeof File === 'function') {
      try {
        const shareFile = new File([blob], fallbackName, { type: mimeType });
        if (!navigator.canShare || navigator.canShare({ files: [shareFile] })) {
          await navigator.share({
            files: [shareFile],
            title: fallbackName,
          });
          return;
        }
      } catch (shareErr) {
        if (shareErr && shareErr.name === 'AbortError') {
          return;
        }
        // Fall through to in-place blob download
      }
    }

    const blobUrl = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = blobUrl;
    link.download = fallbackName;
    link.style.display = 'none';
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(blobUrl), 30000);
    showToast(t('modal.downloaded', { name: fallbackName }));
  } catch (err) {
    showToast(t('modal.downloadError', { message: err.message }));
  } finally {
    activeMediaDownload = false;
  }
}

function closeVideoModal() {
  el.videoModal.hidden = true;
  try {
    el.videoModalPlayer.pause();
  } catch {
    // ignore
  }
  el.videoModalPlayer.removeAttribute('src');
  el.videoModalPlayer.load();
}

async function openDocModal(url, title, localPath = '') {
  const safeUrl = sanitizeUrl(url);
  if (!safeUrl || safeUrl === '#') {
    showToast(t('modal.fileOpenFailed'));
    return;
  }

  const effectivePath = localPath || extractPathFromApiMediaUrl(safeUrl) || title || '';
  const ext = getLowerExt(effectivePath);
  const displayTitle = title || basename(effectivePath) || t('common.document');

  state.docModalRawContent = '';
  el.docModalCopyBtn.hidden = true;
  el.docModalCopyBtn.textContent = t('common.copy');
  el.docModalCopyBtn.classList.remove('copied');
  el.docModalTitle.textContent = displayTitle;
  el.docModalOpen.href = safeUrl;
  el.docModalOpen.hidden = false;

  if (LOCAL_AUDIO_EXTS.has(ext)) {
    el.docModalBody.innerHTML =
      `<div class="binary-preview-box">` +
        `<audio controls preload="metadata" src="${escapeHtml(safeUrl)}" style="width:100%"></audio>` +
        `<a class="btn-primary" style="display:inline-flex;align-items:center;text-decoration:none" href="${escapeHtml(safeUrl)}" target="_blank" rel="noopener noreferrer">${escapeHtml(t('common.openOrDownloadFile'))}</a>` +
      `</div>`;
    el.docModal.hidden = false;
    return;
  }

  if (LOCAL_BINARY_EXTS.has(ext)) {
    const label = ext === '.pdf' ? t('modal.pdfLabel') : t('modal.binaryLabel');
    el.docModalBody.innerHTML =
      `<div class="binary-preview-box">` +
        `<div>${escapeHtml(t('modal.cannotPreviewText', { label }))}</div>` +
        `<a class="btn-primary" style="display:inline-flex;align-items:center;text-decoration:none" href="${escapeHtml(safeUrl)}" target="_blank" rel="noopener noreferrer">${escapeHtml(t('common.openOrDownloadFile'))}</a>` +
      `</div>`;
    el.docModal.hidden = false;
    return;
  }

  el.docModalBody.innerHTML = `<div class="list-placeholder">${escapeHtml(t('common.loading'))}</div>`;
  el.docModal.hidden = false;
  try {
    const res = await fetch(safeUrl);
    if (!res.ok) throw new Error(t('modal.fileReadFailed', { status: res.status }));
    const contentType = String(res.headers.get('content-type') || '').toLowerCase();

    if (contentType.startsWith('image/')) {
      closeDocModal();
      openLightbox(safeUrl, displayTitle);
      return;
    }
    if (contentType.startsWith('video/')) {
      closeDocModal();
      openVideoModal(safeUrl, displayTitle);
      return;
    }
    if (contentType.startsWith('audio/')) {
      el.docModalBody.innerHTML =
        `<div class="binary-preview-box">` +
          `<audio controls preload="metadata" src="${escapeHtml(safeUrl)}" style="width:100%"></audio>` +
          `<a class="btn-primary" style="display:inline-flex;align-items:center;text-decoration:none" href="${escapeHtml(safeUrl)}" target="_blank" rel="noopener noreferrer">${escapeHtml(t('common.openOrDownloadFile'))}</a>` +
        `</div>`;
      return;
    }
    if (contentType.startsWith('application/pdf')) {
      el.docModalBody.innerHTML =
        `<div class="binary-preview-box">` +
          `<div>${escapeHtml(t('modal.pdfCannotPreview'))}</div>` +
          `<a class="btn-primary" style="display:inline-flex;align-items:center;text-decoration:none" href="${escapeHtml(safeUrl)}" target="_blank" rel="noopener noreferrer">${escapeHtml(t('common.openOrDownloadPdf'))}</a>` +
        `</div>`;
      return;
    }

    const text = await res.text();
    if (text.slice(0, 4096).includes('\u0000')) {
      el.docModalBody.innerHTML =
        `<div class="binary-preview-box">` +
          `<div>${escapeHtml(t('modal.binaryCannotPreview'))}</div>` +
          `<a class="btn-primary" style="display:inline-flex;align-items:center;text-decoration:none" href="${escapeHtml(safeUrl)}" target="_blank" rel="noopener noreferrer">${escapeHtml(t('common.openOrDownloadFile'))}</a>` +
        `</div>`;
      return;
    }

    const MAX_PREVIEW_CHARS = 300000;
    const truncated = text.length > MAX_PREVIEW_CHARS;
    const displayText = truncated ? text.slice(0, MAX_PREVIEW_CHARS) : text;
    state.docModalRawContent = text;
    el.docModalCopyBtn.hidden = false;

    const truncBanner = truncated
      ? `<div class="code-viewer-banner">${escapeHtml(t('modal.truncated300'))}</div>`
      : '';
    const isMarkdown = ext === '.md' || ext === '.markdown' || contentType.includes('text/markdown');
    if (isMarkdown) {
      el.docModalBody.innerHTML = `${truncBanner}${renderMarkdown(displayText)}`;
    } else {
      el.docModalBody.innerHTML =
        `${truncBanner}<pre class="code-viewer-pre"><code>${escapeHtml(displayText)}</code></pre>`;
    }
  } catch (err) {
    el.docModalBody.innerHTML = `<div class="error-banner">${escapeHtml(err.message)}</div>`;
  }
}

async function openProjectFileModal(workspace, entry) {
  state.docModalRawContent = '';
  el.docModalCopyBtn.hidden = true;
  el.docModalCopyBtn.textContent = t('common.copy');
  el.docModalCopyBtn.classList.remove('copied');
  el.docModalTitle.textContent = entry.path || entry.name || t('common.file');
  const fallbackUrl = sanitizeUrl(entry.url || '');
  el.docModalOpen.href = fallbackUrl;
  el.docModalOpen.hidden = fallbackUrl === '#';
  el.docModalBody.innerHTML = `<div class="list-placeholder">${escapeHtml(t('modal.fileLoading'))}</div>`;
  el.docModal.hidden = false;

  try {
    const params = new URLSearchParams({ workspace, path: entry.path });
    const data = await fetchJson(`/api/file?${params.toString()}`);
    const safeUrl = sanitizeUrl(data?.url || entry.url || '');
    el.docModalOpen.href = safeUrl;
    el.docModalOpen.hidden = safeUrl === '#';

    if (data?.binary) {
      el.docModalBody.innerHTML =
        `<div class="binary-preview-box">` +
          `<div>${escapeHtml(t('modal.binaryCannotPreviewSize', { size: data.size ? ` (${formatBytes(data.size)})` : '' }))}</div>` +
          (safeUrl !== '#'
            ? `<a class="btn-primary" style="display:inline-flex;align-items:center;text-decoration:none" href="${escapeHtml(safeUrl)}" target="_blank" rel="noopener noreferrer">${escapeHtml(t('common.openOrDownloadFile'))}</a>`
            : '') +
        `</div>`;
      return;
    }

    const content = typeof data?.content === 'string' ? data.content : '';
    state.docModalRawContent = content;
    el.docModalCopyBtn.hidden = false;

    const truncBanner = data?.truncated
      ? `<div class="code-viewer-banner">${escapeHtml(t('modal.truncated200'))}</div>`
      : '';

    if (data?.kind === 'markdown' || entry.kind === 'markdown') {
      el.docModalBody.innerHTML = `${truncBanner}${renderMarkdown(content)}`;
    } else {
      el.docModalBody.innerHTML =
        `${truncBanner}<pre class="code-viewer-pre"><code>${escapeHtml(content)}</code></pre>`;
    }
  } catch (err) {
    el.docModalBody.innerHTML = `<div class="error-banner">${escapeHtml(err.message)}</div>`;
  }
}

function closeDocModal() {
  el.docModal.hidden = true;
  el.docModalBody.innerHTML = '';
  state.docModalRawContent = '';
  el.docModalCopyBtn.hidden = true;
}

function setNewProjectError(msg) {
  if (!msg) {
    el.newProjectError.textContent = '';
    el.newProjectError.hidden = true;
    return;
  }
  el.newProjectError.textContent = msg;
  el.newProjectError.hidden = false;
}

function updateNewProjectPreview() {
  const val = el.newProjectNameInput.value.trim();
  el.newProjectPathPreview.textContent = t('newProject.pathPreview', {
    name: val || t('newProject.namePlaceholderToken'),
  });
  setNewProjectError('');
}

function localizeProjectError(status, rawMsg) {
  const lower = String(rawMsg || '').toLowerCase();
  if (status === 409 || lower.includes('already exists') || lower.includes('exists')) {
    return t('newProject.existsError');
  }
  if (
    status === 400 ||
    lower.includes('invalid') ||
    lower.includes('required') ||
    lower.includes('empty')
  ) {
    return t('newProject.invalidNameError');
  }
  return rawMsg || t('newProject.createFailed');
}

function openNewProjectModal() {
  closeSettings();
  el.newProjectNameInput.value = '';
  updateNewProjectPreview();
  el.newProjectModal.hidden = false;
  requestAnimationFrame(() => {
    el.newProjectNameInput.focus();
  });
}

function closeNewProjectModal({ force = false } = {}) {
  if (state.isCreatingProject && !force) return;
  el.newProjectModal.hidden = true;
  setNewProjectError('');
}

async function handleCreateProjectSubmit(e) {
  e.preventDefault();
  if (state.isCreatingProject) return;

  const name = el.newProjectNameInput.value.trim();
  if (!name) {
    setNewProjectError(t('newProject.emptyNameError'));
    el.newProjectNameInput.focus();
    return;
  }
  if (
    name === '.' ||
    name === '..' ||
    name.startsWith('.') ||
    /[/\\]/.test(name) ||
    !/^[a-zA-Z0-9._-]+$/.test(name)
  ) {
    setNewProjectError(t('newProject.invalidNameError'));
    el.newProjectNameInput.focus();
    return;
  }

  state.isCreatingProject = true;
  el.newProjectSubmitBtn.disabled = true;
  el.newProjectCancelBtn.disabled = true;
  el.newProjectSubmitBtn.textContent = t('common.creating');
  setNewProjectError('');

  try {
    const res = await fetch('/api/workspaces', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
      },
      body: JSON.stringify({ name }),
    });

    let body = null;
    try {
      body = await res.json();
    } catch {
      // ignore non-JSON body
    }

    if (!res.ok) {
      setNewProjectError(localizeProjectError(res.status, body?.error || body?.message));
      el.newProjectNameInput.focus();
      return;
    }

    const createdWs = body?.workspace || { name, path: '' };
    const createdName = createdWs.name || name;
    const createdPath = normalizeWorkspacePath(createdWs.path || '');

    closeNewProjectModal({ force: true });

    await loadWorkspaces();
    if (createdPath && !state.workspaces.some((w) => normalizeWorkspacePath(w.path) === createdPath)) {
      state.workspaces.push({ name: createdName, path: createdPath });
    }

    state.collapsedProjects[createdName] = false;
    saveCollapsedProjects(state.collapsedProjects);

    if (createdPath) {
      state.selectedWorkspace = createdPath;
      localStorage.setItem(STORAGE_KEYS.workspace, createdPath);
    }
    renderWorkspaceSelect();
    startNewChat();
    showToast(t('newProject.createdToast', { name: createdName }));
  } catch (err) {
    setNewProjectError(err?.message || t('newProject.serverUnreachable'));
  } finally {
    state.isCreatingProject = false;
    el.newProjectSubmitBtn.disabled = false;
    el.newProjectCancelBtn.disabled = false;
    el.newProjectSubmitBtn.textContent = t('common.create');
  }
}

/* ---------------- iOS Viewport & Touch Gestures ---------------- */

function setupIosViewportFix() {
  if (!window.visualViewport) return;
  const vv = window.visualViewport;
  let rafId = 0;

  const scrollTerminalToBottom = () => {
    if (el.terminalOutput) {
      el.terminalOutput.scrollTop = el.terminalOutput.scrollHeight;
    }
  };

  const syncViewport = () => {
    const height = Math.round(vv.height);
    const offsetTop = Math.max(0, Math.round(vv.offsetTop));
    el.app.style.height = `${height}px`;
    el.app.style.top = `${offsetTop}px`;

    const keyboardOpen = window.innerHeight - vv.height > 120;
    const wasKeyboardOpen = el.app.classList.contains('keyboard-open');
    el.app.classList.toggle('keyboard-open', keyboardOpen);

    if (el.rightPanel) {
      el.rightPanel.style.height = `${height}px`;
      el.rightPanel.style.top = `${offsetTop}px`;
      el.rightPanel.style.bottom = 'auto';
      el.rightPanel.classList.toggle('keyboard-open', keyboardOpen);
    }
    if (el.drawer) {
      el.drawer.style.height = `${height}px`;
      el.drawer.style.top = `${offsetTop}px`;
      el.drawer.style.bottom = 'auto';
    }

    if (window.scrollY !== 0 || window.scrollX !== 0) {
      window.scrollTo(0, 0);
    }

    if (keyboardOpen && !wasKeyboardOpen) {
      if (state.rightPanelOpen && state.rightPanelTab === 'terminal') {
        scrollTerminalToBottom();
      } else if (isNearBottom(180)) {
        scrollToBottom(true);
      }
    }
  };

  const scheduleSync = () => {
    if (rafId) cancelAnimationFrame(rafId);
    rafId = requestAnimationFrame(() => {
      rafId = 0;
      syncViewport();
    });
  };

  vv.addEventListener('resize', scheduleSync);
  vv.addEventListener('scroll', scheduleSync);
  window.addEventListener('scroll', () => {
    if (window.scrollY !== 0 || window.scrollX !== 0) {
      window.scrollTo(0, 0);
    }
    scheduleSync();
  }, { passive: true });

  if (el.promptInput) {
    el.promptInput.addEventListener('focus', () => {
      syncViewport();
      setTimeout(() => {
        syncViewport();
        scrollToBottom(true);
      }, 120);
      setTimeout(() => {
        syncViewport();
        scrollToBottom(true);
      }, 320);
    });

    el.promptInput.addEventListener('blur', () => {
      setTimeout(syncViewport, 120);
    });
  }

  if (el.terminalInput) {
    el.terminalInput.addEventListener('focus', () => {
      syncViewport();
      setTimeout(() => {
        syncViewport();
        scrollTerminalToBottom();
      }, 120);
      setTimeout(() => {
        syncViewport();
        scrollTerminalToBottom();
      }, 320);
    });

    el.terminalInput.addEventListener('blur', () => {
      setTimeout(syncViewport, 120);
    });
  }

  syncViewport();
}

function setupSwipeGestures() {
  let startX = 0;
  let startY = 0;
  let trackingLeftEdge = false;
  let trackingRightEdge = false;
  let trackingDrawer = false;
  let trackingRightPanel = false;

  document.addEventListener(
    'touchstart',
    (e) => {
      if (e.touches.length !== 1) return;
      const t = e.touches[0];
      startX = t.clientX;
      startY = t.clientY;
      const vw = window.innerWidth || document.documentElement.clientWidth || 0;
      const noPanelOpen = !state.drawerOpen && !state.rightPanelOpen;
      trackingLeftEdge = noPanelOpen && startX <= 24;
      trackingRightEdge = noPanelOpen && vw > 0 && startX >= vw - 24;
      trackingDrawer = state.drawerOpen;
      trackingRightPanel = state.rightPanelOpen;
    },
    { passive: true }
  );

  document.addEventListener(
    'touchend',
    (e) => {
      if (!trackingLeftEdge && !trackingRightEdge && !trackingDrawer && !trackingRightPanel) return;
      const t = e.changedTouches[0];
      const dx = t.clientX - startX;
      const dy = Math.abs(t.clientY - startY);
      if (dy < 60) {
        if (trackingLeftEdge && dx > 55) openDrawer();
        if (trackingDrawer && dx < -55) closeDrawer();
        if (trackingRightEdge && dx < -55) openRightPanel();
        if (trackingRightPanel && dx > 55) closeRightPanel();
      }
      trackingLeftEdge = false;
      trackingRightEdge = false;
      trackingDrawer = false;
      trackingRightPanel = false;
    },
    { passive: true }
  );
}

/* ---------------- Event Listeners ---------------- */

function bindEvents() {
  el.drawerToggleBtn.addEventListener('click', openDrawer);
  el.drawerCloseBtn.addEventListener('click', closeDrawer);
  el.drawerBackdrop.addEventListener('click', closeDrawer);

  // Unified 4-Tab Right Panel
  el.rightPanelBtn.addEventListener('click', toggleRightPanel);
  el.rightPanelCloseBtn.addEventListener('click', closeRightPanel);
  el.rightPanelBackdrop.addEventListener('click', closeRightPanel);

  if (el.rightPanelWorkspaceSelect) {
    el.rightPanelWorkspaceSelect.addEventListener('change', (e) => {
      const nextWs = normalizeWorkspacePath(e.target.value || '');
      state.panelWorkspaceOverride = nextWs;
      state.selectedWorkspace = nextWs;
      localStorage.setItem(STORAGE_KEYS.workspace, nextWs);
      if (el.workspaceSelect) el.workspaceSelect.value = nextWs;
      renderActiveConfigPills();
      syncRightPanelForWorkspace();
      if (state.rightPanelOpen) {
        if (state.rightPanelTab === 'files') loadFilesDirectory(nextWs, '');
        else if (state.rightPanelTab === 'media') loadProjectMedia(nextWs);
        else if (state.rightPanelTab === 'git') refreshGitStatus({ renderSheet: true });
      }
      if (nextWs) showToast(t('panel.projectToast', { name: basename(nextWs) }));
    });
  }

  el.rightPanelTabs.addEventListener('click', (e) => {
    const tabBtn = e.target.closest('.panel-tab');
    if (tabBtn && tabBtn.dataset.panelTab) {
      switchRightPanelTab(tabBtn.dataset.panelTab);
    }
  });

  // Tab 1: Files
  el.filesUpBtn.addEventListener('click', navigateFilesUp);
  el.filesRefreshBtn.addEventListener('click', () => {
    loadFiles(state.filesPath, { force: true });
    showToast(t('files.refreshed'));
  });
  el.filesBreadcrumb.addEventListener('click', (e) => {
    const btn = e.target.closest('[data-files-path]');
    if (btn) {
      loadFiles(btn.dataset.filesPath || '', { force: true });
    }
  });
  el.filesContent.addEventListener('click', (e) => {
    const row = e.target.closest('[data-file-idx]');
    if (!row) return;
    const idx = Number(row.dataset.fileIdx);
    const entry = state.filesEntries[idx];
    if (entry) handleFileEntryClick(entry);
  });

  // Tab 2: Media
  el.mediaRefreshBtn.addEventListener('click', () => {
    renderArtifactsSheet(state.activeConversation);
    loadProjectMedia({ force: true });
    showToast(t('media.refreshed'));
  });

  // Tab 3: Git
  el.gitRefreshBtn.addEventListener('click', () => {
    refreshGitStatus({ renderSheet: true });
    showToast(t('git.refreshed'));
  });
  el.gitContent.addEventListener('click', (e) => {
    const headerBtn = e.target.closest('.git-file-header');
    if (!headerBtn) return;
    const itemEl = headerBtn.closest('.git-file-item');
    if (itemEl && itemEl.dataset.gitFile) {
      toggleGitFileDiff(itemEl, itemEl.dataset.gitFile);
    }
  });

  // Tab 4: Terminal
  el.terminalClearBtn.addEventListener('click', clearTerminalOutput);
  el.terminalStopBtn.addEventListener('click', stopTerminalCommand);
  el.terminalForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (state.terminalRunning) {
      const value = el.terminalInput.value;
      el.terminalInput.value = '';
      await sendTerminalInput(value, { newline: true });
      return;
    }
    runTerminalCommand();
  });
  el.terminalQuickChips.addEventListener('click', async (e) => {
    const stdinChip = e.target.closest('[data-term-stdin]');
    if (stdinChip && state.terminalRunning) {
      const action = stdinChip.dataset.termStdin;
      if (action === 'enter') await sendTerminalInput('', { newline: true });
      else if (action === 'y') await sendTerminalInput('y', { newline: true });
      else if (action === 'n') await sendTerminalInput('n', { newline: true });
      else if (action === 'up') await sendTerminalInput('\x1b[A', { newline: false });
      else if (action === 'down') await sendTerminalInput('\x1b[B', { newline: false });
      else if (action === 'ctrlc') await sendTerminalInput('\x03', { newline: false });
      else if (action === 'ctrld') await sendTerminalInput('\x04', { newline: false });
      return;
    }
    const chip = e.target.closest('[data-term-cmd]');
    if (!chip || !chip.dataset.termCmd) return;
    runTerminalCommand(chip.dataset.termCmd);
  });
  el.terminalOutput.addEventListener('click', () => {
    if (!state.terminalRunning) return;
    const sel = window.getSelection();
    if (sel && sel.toString().length > 0) return;
    el.terminalInput.focus();
  });
  el.terminalInput.addEventListener('keydown', async (e) => {
    if (state.terminalRunning) {
      if (e.ctrlKey && e.key.toLowerCase() === 'c') {
        e.preventDefault();
        await sendTerminalInput('\x03', { newline: false });
      } else if (e.ctrlKey && e.key.toLowerCase() === 'd') {
        e.preventDefault();
        await sendTerminalInput('\x04', { newline: false });
      }
      return;
    }
    if (e.key === 'ArrowUp') {
      if (state.terminalHistory.length === 0) return;
      e.preventDefault();
      const nextIdx = Math.min(state.terminalHistoryIndex + 1, state.terminalHistory.length - 1);
      state.terminalHistoryIndex = nextIdx;
      el.terminalInput.value = state.terminalHistory[nextIdx] || '';
    } else if (e.key === 'ArrowDown') {
      if (state.terminalHistoryIndex <= 0) {
        state.terminalHistoryIndex = -1;
        el.terminalInput.value = '';
        return;
      }
      e.preventDefault();
      state.terminalHistoryIndex -= 1;
      el.terminalInput.value = state.terminalHistory[state.terminalHistoryIndex] || '';
    }
  });

  el.pushToggleBtn.addEventListener('click', handlePushToggle);
  el.pushTestBtn.addEventListener('click', handlePushTest);

  if (el.usageOpenBtn) {
    el.usageOpenBtn.addEventListener('click', openUsageModal);
  }
  if (el.usageRefreshBtn) {
    el.usageRefreshBtn.addEventListener('click', loadUsageStats);
  }
  if (el.usageCloseBtn) {
    el.usageCloseBtn.addEventListener('click', closeUsageModal);
  }
  if (el.usageModal) {
    el.usageModal.addEventListener('click', (e) => {
      if (e.target === el.usageModal) closeUsageModal();
    });
  }

  if (el.desktopHandoffBtn) {
    el.desktopHandoffBtn.addEventListener('click', () => {
      triggerDesktopHandoff({ openModal: false });
    });
  }
  if (el.settingsHandoffBtn) {
    el.settingsHandoffBtn.addEventListener('click', () => {
      triggerDesktopHandoff({ openModal: true });
    });
  }
  if (el.renameChatBtn) {
    el.renameChatBtn.addEventListener('click', openRenameChatModal);
  }
  if (el.chatTitle) {
    el.chatTitle.addEventListener('click', () => {
      if (state.activeConversationId) openRenameChatModal();
    });
  }
  if (el.renameChatCloseBtn) {
    el.renameChatCloseBtn.addEventListener('click', closeRenameChatModal);
  }
  if (el.renameChatCancelBtn) {
    el.renameChatCancelBtn.addEventListener('click', closeRenameChatModal);
  }
  if (el.renameChatModal) {
    el.renameChatModal.addEventListener('click', (e) => {
      if (e.target === el.renameChatModal) closeRenameChatModal();
    });
  }
  if (el.renameChatForm) {
    el.renameChatForm.addEventListener('submit', submitRenameChat);
  }

  if (el.handoffCloseBtn) {
    el.handoffCloseBtn.addEventListener('click', closeHandoffModal);
  }
  if (el.handoffDoneBtn) {
    el.handoffDoneBtn.addEventListener('click', closeHandoffModal);
  }
  if (el.handoffModal) {
    el.handoffModal.addEventListener('click', (e) => {
      if (e.target === el.handoffModal) closeHandoffModal();
    });
  }
  if (el.handoffTextarea) {
    el.handoffTextarea.addEventListener('input', updateHandoffCharCount);
  }
  if (el.handoffCopyBtn) {
    el.handoffCopyBtn.addEventListener('click', async () => {
      const text = el.handoffTextarea ? el.handoffTextarea.value : '';
      if (!text.trim()) return;
      const ok = await copyTextReliable(text, { sourceTextarea: el.handoffTextarea });
      if (ok) {
        setHandoffModalStatus(true);
        el.handoffCopyBtn.classList.add('is-copied');
        el.handoffCopyBtn.textContent = t('handoff.copiedBtn');
        showToast(t('handoff.copiedToast'));
        setTimeout(() => {
          if (el.handoffCopyBtn) {
            el.handoffCopyBtn.classList.remove('is-copied');
            el.handoffCopyBtn.textContent = t('handoff.copyAgain');
          }
        }, 1800);
      } else {
        showToast(t('handoff.manualCopyToast'));
      }
    });
  }

  if (el.queueBar) {
    el.queueBar.addEventListener('click', (e) => {
      const sendNowBtn = e.target.closest('[data-queue-send-now]');
      if (sendNowBtn) {
        sendQueuedItemNow(sendNowBtn.dataset.queueSendNow);
        return;
      }
      const removeBtn = e.target.closest('[data-queue-remove]');
      if (removeBtn) {
        removeQueuedItem(removeBtn.dataset.queueRemove);
      }
    });
  }

  if (el.activeModelChip) {
    el.activeModelChip.addEventListener('click', (e) => {
      e.stopPropagation();
      toggleModelPicker();
    });
  }

  if (el.modelPickerMenu) {
    el.modelPickerMenu.addEventListener('click', (e) => {
      if (e.target.closest('[data-model-picker-close]')) {
        closeModelPicker();
        return;
      }
      const item = e.target.closest('[data-pick-model]');
      if (item && item.dataset.pickModel) {
        setSelectedModel(item.dataset.pickModel, { notify: true });
        closeModelPicker();
      }
    });
  }

  if (el.effortSelector) {
    el.effortSelector.addEventListener('click', (e) => {
      const btn = e.target.closest('.mode-pill');
      if (!btn) return;
      setSelectedEffort(btn.dataset.effort || '');
    });
  }

  el.modeSelector.addEventListener('click', (e) => {
    const btn = e.target.closest('.mode-pill');
    if (!btn) return;
    setSelectedMode(btn.dataset.mode || '');
  });

  el.attachBtn.addEventListener('click', () => {
    el.fileUploadInput.click();
  });

  el.fileUploadInput.addEventListener('change', async () => {
    try {
      await handleFileSelection(el.fileUploadInput.files);
    } finally {
      el.fileUploadInput.value = '';
    }
  });

  el.promptInput.addEventListener('paste', (e) => {
    const items = e.clipboardData?.items;
    if (!items) return;
    const files = [];
    for (const item of items) {
      if (item.kind === 'file') {
        const f = item.getAsFile();
        if (f) files.push(f);
      }
    }
    if (files.length > 0) {
      e.preventDefault();
      handleFileSelection(files);
    }
  });

  el.attachmentBar.addEventListener('click', (e) => {
    const removeBtn = e.target.closest('[data-remove-att-id]');
    if (!removeBtn) return;
    const id = Number(removeBtn.dataset.removeAttId);
    state.pendingAttachments = state.pendingAttachments.filter((a) => a.id !== id);
    renderAttachmentBar();
    updateSendButtonState();
  });

  el.slashBtn.addEventListener('click', (e) => {
    e.stopPropagation();
    toggleSlashMenu();
  });

  el.slashMenu.addEventListener('click', (e) => {
    const item = e.target.closest('[data-slash-cmd]');
    if (item && item.dataset.slashCmd) {
      insertSlashCommand(item.dataset.slashCmd);
    }
  });

  if (el.langSelector) {
    el.langSelector.addEventListener('click', (e) => {
      const btn = e.target.closest('.mode-pill');
      if (!btn || !btn.dataset.lang) return;
      const next = btn.dataset.lang;
      if (next === getLang()) return;
      setLang(next);
      refreshLocalizedUI();
    });
  }

  el.settingsBtn.addEventListener('click', (e) => {
    e.stopPropagation();
    toggleSettings();
  });
  el.settingsCloseBtn.addEventListener('click', closeSettings);
  document.addEventListener('click', (e) => {
    if (
      state.settingsOpen &&
      !el.settingsPopover.contains(e.target) &&
      !el.settingsBtn.contains(e.target)
    ) {
      closeSettings();
    }
    if (
      state.slashMenuOpen &&
      !el.slashMenu.contains(e.target) &&
      !el.slashBtn.contains(e.target) &&
      e.target !== el.promptInput
    ) {
      closeSlashMenu();
    }
    if (
      state.modelPickerOpen &&
      el.modelPickerMenu &&
      !el.modelPickerMenu.contains(e.target) &&
      (!el.activeModelChip || !el.activeModelChip.contains(e.target))
    ) {
      closeModelPicker();
    }
  });

  el.newChatBtn.addEventListener('click', startNewChat);
  el.newProjectBtn.addEventListener('click', openNewProjectModal);
  el.newProjectCloseBtn.addEventListener('click', () => closeNewProjectModal());
  el.newProjectCancelBtn.addEventListener('click', () => closeNewProjectModal());
  el.newProjectModal.addEventListener('click', (e) => {
    if (e.target === el.newProjectModal) closeNewProjectModal();
  });
  el.newProjectNameInput.addEventListener('input', updateNewProjectPreview);
  el.newProjectForm.addEventListener('submit', handleCreateProjectSubmit);

  el.refreshListBtn.addEventListener('click', () => {
    loadWorkspaces();
    loadConversations();
    checkHealth();
    showToast(t('drawer.projectsRefreshed'));
  });

  el.searchInput.addEventListener('input', () => {
    const val = el.searchInput.value;
    state.searchQuery = val;
    el.searchClearBtn.hidden = val.length === 0;
    clearTimeout(searchDebounceTimer);
    searchDebounceTimer = setTimeout(() => loadConversations(val), 240);
  });

  el.searchClearBtn.addEventListener('click', () => {
    el.searchInput.value = '';
    state.searchQuery = '';
    el.searchClearBtn.hidden = true;
    loadConversations('');
    el.searchInput.focus();
  });

  el.conversationList.addEventListener('click', (e) => {
    const newBtn = e.target.closest('.project-new-btn');
    if (newBtn) {
      e.stopPropagation();
      startNewChatInProject(newBtn.dataset.projectPath || '', newBtn.dataset.projectName || '');
      return;
    }

    const toggleBtn = e.target.closest('.project-toggle');
    if (toggleBtn && toggleBtn.dataset.projectKey) {
      const key = toggleBtn.dataset.projectKey;
      const groupEl = toggleBtn.closest('.project-group');
      if (groupEl) {
        const nextCollapsed = !groupEl.classList.contains('collapsed');
        groupEl.classList.toggle('collapsed', nextCollapsed);
        toggleBtn.setAttribute('aria-expanded', String(!nextCollapsed));
        const chevron = toggleBtn.querySelector('.project-chevron');
        if (chevron) chevron.textContent = nextCollapsed ? '▸' : '▾';
        if (!state.searchQuery.trim()) {
          state.collapsedProjects[key] = nextCollapsed;
          saveCollapsedProjects(state.collapsedProjects);
        }
      }
      return;
    }

    const item = e.target.closest('.conv-item');
    if (item && item.dataset.convId) {
      openConversation(item.dataset.convId);
    }
  });

  function handleDelegatedMediaClick(e) {
    if (e._mediaHandled) return false;

    const downloadLink = e.target.closest('[data-media-download="true"], .media-download-link');
    if (downloadLink) {
      e.preventDefault();
      e._mediaHandled = true;
      const href = downloadLink.getAttribute('href') || '';
      const name = downloadLink.dataset.downloadName || downloadLink.getAttribute('download') || '';
      downloadMediaInPlace(href, name);
      return true;
    }

    const lightboxImg = e.target.closest('[data-lightbox-src]');
    if (lightboxImg) {
      e.preventDefault();
      e._mediaHandled = true;
      openLightbox(lightboxImg.dataset.lightboxSrc, lightboxImg.dataset.lightboxTitle);
      return true;
    }

    const localLink = e.target.closest('[data-local-kind]');
    if (localLink) {
      e.preventDefault();
      e._mediaHandled = true;
      const kind = localLink.dataset.localKind;
      const mediaUrl = localLink.dataset.mediaUrl || localLink.getAttribute('href') || '';
      const title = localLink.dataset.mediaTitle || localLink.textContent?.trim() || t('common.file');
      const localPath = localLink.dataset.localPath || '';
      if (kind === 'image') {
        openLightbox(mediaUrl, title);
      } else if (kind === 'video') {
        openVideoModal(mediaUrl, title);
      } else {
        openDocModal(mediaUrl, title, localPath);
      }
      return true;
    }

    const videoBtn = e.target.closest('[data-video-src]');
    if (videoBtn) {
      e.preventDefault();
      e._mediaHandled = true;
      openVideoModal(videoBtn.dataset.videoSrc, videoBtn.dataset.videoTitle);
      return true;
    }

    const docBtn = e.target.closest('[data-doc-url]');
    if (docBtn) {
      e.preventDefault();
      e._mediaHandled = true;
      openDocModal(docBtn.dataset.docUrl, docBtn.dataset.docTitle);
      return true;
    }

    return false;
  }

  el.messageList.addEventListener('click', (e) => {
    const permBtn = e.target.closest('[data-perm-req]');
    if (permBtn) {
      e.preventDefault();
      const cardEl = permBtn.closest('.permission-card');
      submitPermissionDecision(
        permBtn.dataset.permJob || state.activeJobId || '',
        permBtn.dataset.permReq || '',
        permBtn.dataset.permOpt ?? '',
        cardEl
      );
      return;
    }
    const olderBtn = e.target.closest('.load-older-btn');
    if (olderBtn) {
      loadOlderMessages();
      return;
    }
    handleDelegatedMediaClick(e);
  });

  el.rightPanel.addEventListener('click', (e) => {
    handleDelegatedMediaClick(e);
  });

  el.docModalBody.addEventListener('click', (e) => {
    handleDelegatedMediaClick(e);
  });

  el.modelSelect.addEventListener('change', () => {
    setSelectedModel(el.modelSelect.value, { notify: true });
  });

  el.workspaceSelect.addEventListener('change', () => {
    state.selectedWorkspace = el.workspaceSelect.value;
    localStorage.setItem(STORAGE_KEYS.workspace, state.selectedWorkspace);
    renderActiveConfigPills();
    if (!state.activeConversationId) {
      updateTopbarForConversation(null);
      syncRightPanelForWorkspace();
    }
    showToast(t('settings.projectSelected'));
  });

  // Quick prompt chips
  el.emptyState.addEventListener('click', (e) => {
    const chip = e.target.closest('.prompt-chip');
    if (chip && chip.dataset.prompt) {
      sendPrompt(chip.dataset.prompt);
    }
  });

  // Composer input & submit
  el.promptInput.addEventListener('input', () => {
    autoResizeInput();
    updateSendButtonState();
    const val = el.promptInput.value;
    if (val.startsWith('/') && !/\s/.test(val)) {
      renderSlashMenu(val);
    } else if (state.slashMenuOpen) {
      closeSlashMenu();
    }
  });

  const isCoarsePointer = window.matchMedia('(pointer: coarse)').matches;
  el.promptInput.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && !e.shiftKey && !isCoarsePointer) {
      e.preventDefault();
      if (!el.sendBtn.disabled) {
        sendPrompt();
      }
    }
  });

  el.composerForm.addEventListener('submit', (e) => {
    e.preventDefault();
    sendPrompt();
  });

  el.stopBtn.addEventListener('click', stopStreaming);

  // Scroll tracking
  el.chatScroll.addEventListener('scroll', updateScrollButton, { passive: true });
  el.scrollBottomBtn.addEventListener('click', () => scrollToBottom(false));

  // Delegated clicks for copy code, lightbox images, and markdown artifact preview
  document.addEventListener('click', async (e) => {
    const copyBtn = e.target.closest('.code-copy-btn');
    if (copyBtn) {
      const rawId = copyBtn.dataset.copyId || '';
      const code = rawId.startsWith('live:')
        ? liveCodeBlockStore[Number(rawId.slice(5))]
        : codeBlockStore[Number(rawId)];
      if (typeof code === 'string') {
        try {
          await navigator.clipboard.writeText(code);
          copyBtn.textContent = t('common.copied');
          copyBtn.classList.add('copied');
          setTimeout(() => {
            copyBtn.textContent = t('common.copy');
            copyBtn.classList.remove('copied');
          }, 1600);
        } catch {
          showToast(t('common.copyUnsupported'));
        }
      }
      return;
    }

    handleDelegatedMediaClick(e);
  });

  el.lightboxCloseBtn.addEventListener('click', closeLightbox);
  el.lightbox.addEventListener('click', (e) => {
    if (e.target === el.lightbox || e.target.classList.contains('lightbox-stage')) {
      closeLightbox();
    }
  });

  el.videoModalCloseBtn.addEventListener('click', closeVideoModal);
  el.videoModal.addEventListener('click', (e) => {
    if (e.target === el.videoModal || e.target.classList.contains('lightbox-stage')) {
      closeVideoModal();
    }
  });

  el.docModalCopyBtn.addEventListener('click', async () => {
    if (!state.docModalRawContent) return;
    try {
      await navigator.clipboard.writeText(state.docModalRawContent);
      el.docModalCopyBtn.textContent = t('common.copied');
      el.docModalCopyBtn.classList.add('copied');
      setTimeout(() => {
        el.docModalCopyBtn.textContent = t('common.copy');
        el.docModalCopyBtn.classList.remove('copied');
      }, 1600);
    } catch {
      showToast(t('common.copyUnsupported'));
    }
  });

  el.docModalCloseBtn.addEventListener('click', closeDocModal);
  el.docModal.addEventListener('click', (e) => {
    if (e.target === el.docModal) closeDocModal();
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      closeSlashMenu();
      closeModelPicker();
      closeNewProjectModal();
      closeRenameChatModal();
      closeUsageModal();
      closeHandoffModal();
      closeVideoModal();
      closeLightbox();
      closeDocModal();
      closeSettings();
      closeRightPanel();
      closeDrawer();
    }
  });

  const saveScrollBeforeBackground = () => {
    const anchor = captureScrollAnchor();
    if (anchor) {
      state.backgroundScrollAnchor = anchor;
    }
  };

  const handleReturnToForeground = () => {
    if (document.visibilityState === 'hidden') {
      saveScrollBeforeBackground();
      return;
    }
    const savedAnchor = state.backgroundScrollAnchor;
    if (savedAnchor && savedAnchor.convId === state.activeConversationId) {
      requestAnimationFrame(() => restoreScrollAnchor(savedAnchor));
    }
    resumeTerminalIfNeeded();
    if (state.activeJobId && state.activeJobPollNow) {
      state.activeJobPollNow();
      return;
    }
    if (state.activeConversationId) {
      checkAndResumeActiveJob(state.activeConversationId, {
        fromVisibility: true,
        savedAnchor,
      });
      return;
    }
    resumeSessionJobIfNeeded();
  };

  document.addEventListener('visibilitychange', handleReturnToForeground);
  window.addEventListener('pageshow', (e) => {
    if (e.persisted) handleReturnToForeground();
  });
  window.addEventListener('online', handleReturnToForeground);

  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.addEventListener('message', (event) => {
      const msg = event.data;
      if (msg && msg.type === 'open-conversation' && typeof msg.conversationId === 'string' && msg.conversationId) {
        openConversation(msg.conversationId, { closeDrawerOnMobile: true });
      }
    });
  }

  window.addEventListener('hashchange', () => {
    const hashMatch = location.hash.match(/^#c=(.+)$/);
    if (hashMatch) {
      const id = decodeURIComponent(hashMatch[1]);
      if (id && id !== state.activeConversationId) {
        openConversation(id, { closeDrawerOnMobile: true });
      }
    }
  });

  window.addEventListener('pagehide', () => {
    saveScrollBeforeBackground();
    stopConversationWatch();
    if (state.terminalRunning) {
      stopTerminalCommand();
    }
  });
}

/* ---------------- Language Switcher & Refresh ---------------- */

function renderLangSelector() {
  if (!el.langSelector) return;
  const current = getLang();
  for (const btn of el.langSelector.querySelectorAll('.mode-pill')) {
    const active = btn.dataset.lang === current;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-checked', String(active));
  }
}

function refreshLocalizedUI() {
  renderLangSelector();
  renderModelSelect();
  renderWorkspaceSelect();
  renderActiveConfigPills();
  renderConversationList();
  updateTopbarForConversation(state.activeConversation);
  setStreamingUI(state.isStreaming);
  renderQueueBar();
  renderAttachmentBar();
  if (state.slashMenuOpen) {
    renderSlashMenu(el.promptInput.value.startsWith('/') ? el.promptInput.value : '');
  }
  if (state.modelPickerOpen) {
    renderModelPicker();
  }
  updatePushUI({
    hint:
      !state.pushSupported
        ? isIosDevice() && !isStandaloneMode()
          ? t('push.iosHint')
          : t('push.browserUnsupported')
        : '',
  });
  checkHealth();
  renderFilesTab();
  renderArtifactsSheet(state.activeConversation);
  renderProjectMediaSection();
  renderGitSheet();
  setTerminalRunningUI(state.terminalRunning);
  if (!state.terminalHasOutput) {
    el.terminalOutput.innerHTML = `<span class="term-muted">${escapeHtml(t('terminal.placeholderOutput'))}</span>`;
  }
  if (state.activeConversation && Array.isArray(state.activeConversation.messages) && !state.isStreaming) {
    const anchor = captureScrollAnchor();
    renderMessages(state.activeConversation.messages, { hasMore: state.hasMoreMessages });
    if (anchor) restoreScrollAnchor(anchor);
  }
  if (el.usageModal && !el.usageModal.hidden) {
    loadUsageStats();
  }
  if (el.newProjectModal && !el.newProjectModal.hidden) {
    updateNewProjectPreview();
  }
}

/* ---------------- Init ---------------- */

async function init() {
  i18n.applyDomTranslations();
  renderLangSelector();
  setupIosViewportFix();
  setupSwipeGestures();
  renderModeSelector();
  renderEffortSelector();
  renderActiveModelChip();
  renderTerminalChips();
  bindEvents();
  updateTopbarForConversation(null);
  updateRightPanelHeader();
  initServiceWorkerAndPush();

  await Promise.all([checkHealth(), loadModelsAndWorkspaces(), loadConversations()]);

  const hashMatch = location.hash.match(/^#c=(.+)$/);
  if (hashMatch) {
    const id = decodeURIComponent(hashMatch[1]);
    if (id) {
      await openConversation(id, { closeDrawerOnMobile: false });
      return;
    }
  }

  const resumedSession = await resumeSessionJobIfNeeded();
  if (resumedSession) {
    return;
  }

  syncRightPanelForWorkspace();
}

init();
