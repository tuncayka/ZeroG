/* ZeroG i18n — Lightweight zero-dependency English / Turkish localization */
(function initZeroGi18n(global) {
  'use strict';

  const STORAGE_KEY = 'zerog_lang';
  const SUPPORTED_LANGS = new Set(['en', 'tr']);

  const DICTS = {
    en: {
      // Common
      'common.close': 'Close',
      'common.cancel': 'Cancel',
      'common.save': 'Save',
      'common.create': 'Create',
      'common.creating': 'Creating...',
      'common.refresh': 'Refresh',
      'common.loading': 'Loading...',
      'common.copy': 'Copy',
      'common.copied': 'Copied',
      'common.copyFailed': 'Could not copy',
      'common.copyUnsupported': 'Clipboard copy is not supported',
      'common.open': 'Open',
      'common.preview': 'Preview',
      'common.download': 'Download',
      'common.downloadOrSave': 'Download / Save',
      'common.expand': 'Expand',
      'common.remove': 'Remove',
      'common.clear': 'Clear',
      'common.stop': 'Stop',
      'common.send': 'Send',
      'common.run': 'Run',
      'common.select': 'Select',
      'common.file': 'File',
      'common.image': 'Image',
      'common.video': 'Video',
      'common.folder': 'Folder',
      'common.code': 'code',
      'common.document': 'Document',
      'common.media': 'media',
      'common.mediaCap': 'Media',
      'common.other': 'Other',
      'common.general': 'General',
      'common.noData': 'No data',
      'common.openInNewTab': 'Open in new tab',
      'common.openOrDownloadFile': 'Open / Download File',
      'common.openOrDownloadPdf': 'Open / Download PDF',
      'common.errorGeneric': 'An error occurred.',
      'common.serverError': 'Server error ({status})',
      'common.connectionError': 'Connection error',
      'common.connectionLost': 'Connection lost',
      'common.notSpecified': 'Not specified',

      // Drawer & Sidebar
      'drawer.aria': 'Conversations',
      'drawer.closeAria': 'Close menu',
      'drawer.openAria': 'Open conversations menu',
      'drawer.newChat': 'New Chat',
      'drawer.searchPlaceholder': 'Search projects or chats...',
      'drawer.searchAria': 'Search projects or chats',
      'drawer.searchClearAria': 'Clear search',
      'drawer.projectsLabel': 'PROJECTS',
      'drawer.newProject': 'New Project',
      'drawer.newProjectAria': 'Create new project',
      'drawer.loadingProjects': 'Loading projects...',
      'drawer.connecting': 'Connecting...',
      'drawer.refreshChatsAria': 'Refresh conversations',
      'drawer.noProjectsSearch': 'No projects or chats match your search.',
      'drawer.noProjectsEmpty': 'No projects found yet. Create one with New Project.',
      'drawer.noChatsYet': 'No chats yet',
      'drawer.untitledChat': 'Untitled chat',
      'drawer.newChatInProject': 'New chat in {name}',
      'drawer.chatsLoadFailed': 'Could not load conversations: {message}',
      'drawer.projectsRefreshed': 'Projects refreshed',

      // Health status
      'health.connected': 'ZeroG connected',
      'health.noCli': 'Server connected (no CLI)',
      'health.offline': 'Disconnected',

      // Topbar
      'topbar.newChat': 'New Chat',
      'topbar.chat': 'Chat',
      'topbar.renameAria': 'Rename conversation',
      'topbar.renameTitle': 'Rename title',
      'topbar.liveTitle': 'Following desktop session live',
      'topbar.live': 'Live',
      'topbar.handoffAria': 'Hand off to Desktop',
      'topbar.handoffTitle': 'Hand off to Desktop (Cmd+V)',
      'topbar.projectPanelAria': 'Project Panel',
      'topbar.projectPanelTitle': 'Project Panel (Files, Media, Git, Terminal)',
      'topbar.settingsAria': 'Settings',
      'topbar.settingsTitle': 'Settings',

      // Settings Popover
      'settings.aria': 'Chat settings',
      'settings.title': 'Settings',
      'settings.closeAria': 'Close settings',
      'settings.model': 'Model',
      'settings.projectForNewChats': 'Project (for new chats)',
      'settings.defaultDir': 'Default directory',
      'settings.savedHint': 'Model and project preferences are saved on this device.',
      'settings.language': 'Language',
      'settings.languageAria': 'Language',
      'settings.pushTitle': 'Notifications (Push)',
      'settings.pushToggleAria': 'Toggle push notifications',
      'settings.pushTest': 'Test Notification',
      'settings.handoffBtn': '📋 Hand off to Desktop',
      'settings.usageBtn': '📊 Usage',
      'settings.modelNotFound': 'No models found',
      'settings.projectSelected': 'Project selected',

      // Push Notifications
      'push.unsupported': 'Unsupported',
      'push.busy': 'Working...',
      'push.on': 'On',
      'push.off': 'Off',
      'push.iosHint': 'Add to Home Screen is required for notifications on iOS Safari.',
      'push.browserUnsupported': 'This browser does not support Web Push notifications.',
      'push.disabledToast': 'Push notifications disabled',
      'push.deniedHint': 'Notification permission was denied. You can allow it in browser settings.',
      'push.deniedToast': 'Notification permission denied',
      'push.vapidFailed': 'Could not fetch VAPID key',
      'push.enabledToast': 'Push notifications enabled',
      'push.errorToast': 'Notification error: {message}',
      'push.sending': 'Sending...',
      'push.testSent': 'Test notification sent',
      'push.noActiveSub': 'No active subscription found',
      'push.testFailed': 'Test notification failed: {message}',

      // Empty State & Quick Prompts
      'empty.subtitle': 'Direct access to your Antigravity sessions over Tailscale.',
      'empty.prompt1Label': 'Summarize recent git changes',
      'empty.prompt1Text': 'Summarize the recent git changes in the current project.',
      'empty.prompt2Label': 'Inspect project structure',
      'empty.prompt2Text': 'Briefly explain the folder structure and key components of this project.',
      'empty.prompt3Label': 'Check running services',
      'empty.prompt3Text': 'Check running services and open ports.',
      'empty.configProject': 'Project',
      'empty.configModel': 'Model',
      'empty.configEffort': 'Effort',
      'empty.configMode': 'Mode',

      // Composer
      'composer.scrollBottomAria': 'Scroll to bottom',
      'composer.working': 'Working...',
      'composer.slashMenuAria': 'Quick commands',
      'composer.modelPickerAria': 'Model picker',
      'composer.queueBarAria': 'Queued messages',
      'composer.activeModelTitle': 'Change active model',
      'composer.activeModelTitleFull': 'Model: {model} — tap to change',
      'composer.modelSelect': 'Select model',
      'composer.modelLoading': 'Model...',
      'composer.effortAria': 'Thinking effort',
      'composer.effortLabel': 'Effort',
      'composer.modeAria': 'Working mode',
      'composer.modeLabel': 'Mode',
      'composer.attachmentsAria': 'Attached files',
      'composer.attachAria': 'Attach photo or file',
      'composer.attachTitle': 'Attach File / Photo',
      'composer.slashAria': 'Quick commands',
      'composer.slashTitle': 'Quick Commands (/)',
      'composer.inputPlaceholder': 'Write a message...',
      'composer.inputAria': 'Write a message',
      'composer.stopAria': 'Stop',
      'composer.stopTitle': 'Stop',
      'composer.sendAria': 'Send',
      'composer.sendTitle': 'Send',
      'composer.queueSend': 'Add to queue',
      'composer.attachUploading': 'Files are uploading, please wait...',
      'composer.attachDefaultPrompt': 'Inspect the attached files.',
      'composer.attachRemoveAria': 'Remove file',
      'composer.uploadFailed': 'Upload failed ({status})',
      'composer.fileUploadError': 'Could not upload file: {message}',
      'composer.queuedToast': 'Message added to queue',
      'composer.queueBadge': 'Queued',
      'composer.queueSendNow': 'Send Now',
      'composer.queueRemoveAria': 'Remove from queue',

      // Model Picker
      'modelPicker.title': 'Model Picker',
      'modelPicker.closeAria': 'Close model picker',
      'modelPicker.loading': 'Loading models...',
      'modelPicker.empty': 'No available models found.',

      // Slash Commands
      'slash.plan': 'Draft a step-by-step plan first',
      'slash.swarm': 'Solve with a parallel agent team',
      'slash.grillMe': 'Clarify design with Q&A',
      'slash.compact': 'Summarize conversation context',
      'slash.goal': 'Run in long-horizon goal mode',
      'slash.boost': 'Deep analysis and multi-pass verification',
      'slash.learn': 'Save this solution as a persistent rule',

      // Messages & Streaming
      'chat.loading': 'Loading conversation...',
      'chat.loadFailed': 'Could not load conversation: {message}',
      'chat.loadOlder': '↑ Load older messages',
      'chat.loadOlderFailed': 'Could not load older messages: {message}',
      'chat.newChatToast': 'New chat',
      'chat.newChatInProjectToast': 'New chat: {name}',
      'chat.thinking': 'Thinking',
      'chat.toolCount': '{count} tools',
      'chat.toolSingle': 'tool',
      'chat.thinkingTools': 'Thinking / Tools',
      'chat.copyMsgAria': 'Copy message',
      'chat.reuseMsgAria': 'Copy to input',
      'chat.reuseLabel': 'Reuse',
      'chat.retryBtn': '↻ Retry',
      'chat.waitActiveResponse': 'Wait for the current response to finish first.',
      'chat.responseDone': 'Response completed.',
      'chat.stopped': 'Stopped.',
      'chat.responseStopped': 'Response stopped.',
      'chat.responseStoppedToast': 'Response stopped',
      'chat.requestFailed': 'Request failed ({status})',
      'chat.requestStartFailed': 'Could not start request.',
      'chat.reconnecting': 'Reconnecting...',
      'chat.liveWaitingPerm': '🔐 Waiting for approval: {title}',
      'chat.liveRunningTool': 'Running: {tool}...',
      'chat.liveThinking': 'Thinking...',

      // Permission Approval
      'perm.allowOnce': 'Allow Once',
      'perm.allowAlways': 'Always Allow',
      'perm.rejectOnce': 'Deny',
      'perm.rejectAlways': 'Always Deny',
      'perm.cancelAction': 'Cancel',
      'perm.badge': '🔐 Approval Required',
      'perm.defaultTitle': 'Action permission required',
      'perm.shortTitle': 'Action permission',
      'perm.approvedToast': 'Approval sent, continuing...',
      'perm.rejectedToast': 'Action denied',
      'perm.sendFailed': 'Could not send approval: {message}',

      // Right Panel
      'panel.aria': 'Project Panel',
      'panel.title': 'Project Panel',
      'panel.selectProjectAria': 'Select project',
      'panel.selectProjectPlaceholder': 'Select project...',
      'panel.noProjectFound': 'No projects found',
      'panel.closeAria': 'Close panel',
      'panel.tabsAria': 'Panel tabs',
      'panel.tabFiles': 'Files',
      'panel.tabMedia': 'Media',
      'panel.tabGit': 'Git',
      'panel.tabTerminal': 'Terminal',
      'panel.projectToast': 'Project: {name}',
      'panel.noActiveProject': 'No active project selected',

      // Files Tab
      'files.upAria': 'Go to parent folder',
      'files.upTitle': 'Parent folder (..)',
      'files.breadcrumbAria': 'Folder path',
      'files.refreshAria': 'Refresh files',
      'files.selectProject': 'Select a project to view files.',
      'files.noProjectSelected': 'No project selected',
      'files.loading': 'Loading files...',
      'files.emptyFolder': 'This folder is empty.',
      'files.loadFailed': 'Could not load files.',
      'files.refreshed': 'Files refreshed',

      // Media Tab
      'media.summaryDefault': 'Chat & project media',
      'media.summaryCounts': '{ws} • {chat} chat, {proj} project',
      'media.refreshAria': 'Refresh media',
      'media.chatArtifactsTitle': 'Chat Outputs',
      'media.chatArtifactsEmpty': 'No media or files in this chat yet.',
      'media.projectMediaTitle': 'Project Media',
      'media.projectMediaSelect': 'Select a project to view project media.',
      'media.projectMediaScanning': 'Scanning project media...',
      'media.projectMediaEmpty': 'No videos or images found in this project.',
      'media.projectMediaFailed': 'Could not load project media.',
      'media.videosSection': 'Videos ({count})',
      'media.imagesSection': 'Images ({count})',
      'media.docsSection': 'Documents & Files ({count})',
      'media.noProject': 'No project',
      'media.refreshed': 'Media refreshed',

      // Git Tab
      'git.subtitleDefault': 'Active project status',
      'git.refreshAria': 'Refresh Git status',
      'git.loading': 'Loading Git status...',
      'git.selectProject': 'Select a project to view Git status.',
      'git.notRepo': 'This project is not a Git repository.',
      'git.changesCount': '{ws} • {count} changes',
      'git.cleanTree': 'Working tree clean. No changes.',
      'git.diffEmpty': 'No diff to display.',
      'git.diffTruncated': 'Diff was truncated because it is too long.',
      'git.diffLoading': 'Loading diff...',
      'git.refreshed': 'Git status refreshed',

      // Terminal Tab
      'terminal.clearTitle': 'Clear output',
      'terminal.placeholderOutput': 'Type a command below or pick a quick command.',
      'terminal.outputCleared': 'Output cleared.',
      'terminal.quickChipsAria': 'Quick commands',
      'terminal.inputPlaceholder': 'Type a command...',
      'terminal.stdinPlaceholder': 'Type input (Enter sends)...',
      'terminal.inputAria': 'Terminal command',
      'terminal.chipEnterTitle': 'Send Enter',
      'terminal.chipYTitle': 'Send y + Enter',
      'terminal.chipNTitle': 'Send n + Enter',
      'terminal.chipUpTitle': 'Up arrow',
      'terminal.chipDownTitle': 'Down arrow',
      'terminal.chipCtrlCTitle': 'Ctrl+C (Interrupt)',
      'terminal.chipCtrlDTitle': 'Ctrl+D (EOF)',
      'terminal.chipRecentTitle': 'Recent command',
      'terminal.noRunningCmd': 'No running command to send input to.',
      'terminal.stdinFailed': 'Could not send input',
      'terminal.stdinError': 'Could not send terminal input.',
      'terminal.error': 'Terminal error',
      'terminal.badgeError': 'error',
      'terminal.badgeDone': 'done',
      'terminal.badgeRunning': 'running',
      'terminal.badgeStopped': 'stopped',
      'terminal.reconnectFailed': 'Could not reconnect to stream ({status})',
      'terminal.stoppedLog': '\n[Stopped]\n',
      'terminal.errorPrefix': '[Error]',
      'terminal.stopFirst': 'Stop the running command first.',
      'terminal.selectProjectFirst': 'Select a project first to use Terminal.',
      'terminal.startFailed': 'Could not start command ({status})',

      // Modals (Video, Lightbox, Doc)
      'modal.videoAria': 'Video player',
      'modal.videoDownloadAria': 'Download or save video',
      'modal.videoOpenFailed': 'Could not open video',
      'modal.lightboxAria': 'Image preview',
      'modal.lightboxDownloadAria': 'Download or save image',
      'modal.imageOpenFailed': 'Could not open image',
      'modal.downloadMissing': 'No file to download',
      'modal.downloadInProgress': 'Download already in progress...',
      'modal.downloadPreparing': 'Preparing: {name}',
      'modal.downloaded': 'Downloaded: {name}',
      'modal.downloadError': 'Download error: {message}',
      'modal.docAria': 'File preview',
      'modal.fileOpenFailed': 'Could not open file',
      'modal.fileLoading': 'Loading file...',
      'modal.fileReadFailed': 'Could not read file ({status})',
      'modal.pdfLabel': 'PDF document',
      'modal.binaryLabel': 'Binary file',
      'modal.cannotPreviewText': '{label} cannot be previewed as text.',
      'modal.pdfCannotPreview': 'PDF document cannot be previewed as text.',
      'modal.binaryCannotPreview': 'Binary file cannot be previewed as text.',
      'modal.binaryCannotPreviewSize': 'Binary file cannot be previewed as text{size}.',
      'modal.truncated300': 'File is large; showing first 300 KB.',
      'modal.truncated200': 'File is large; showing first 200 KB.',

      // New Project Modal
      'newProject.title': 'New Project',
      'newProject.folderName': 'Project folder name',
      'newProject.placeholder': 'new_project_name',
      'newProject.pathPreview': '~/projects/apps/{name}',
      'newProject.namePlaceholderToken': '<name>',
      'newProject.existsError': 'A project with this name already exists.',
      'newProject.invalidNameError': 'Invalid project name. Use only letters, numbers, hyphens (-), underscores (_), and dots (.).',
      'newProject.createFailed': 'Could not create project. Please try again.',
      'newProject.emptyNameError': 'Please enter a project name.',
      'newProject.createdToast': 'Project created: {name}',
      'newProject.serverUnreachable': 'Could not reach the server. Please try again.',

      // Usage Modal
      'usage.title': '📊 Token Usage',
      'usage.loading': 'Loading usage data...',
      'usage.loadFailed': 'Could not load usage data: {message}',
      'usage.turns': '{count} turns',
      'usage.chats': '{count} chats',
      'usage.input': 'Input',
      'usage.output': 'Output',
      'usage.cache': 'Cache',
      'usage.cacheShort': 'cache {rate}%',
      'usage.reset': 'Resets: {time}',
      'usage.rateLimitDefaultMsg': 'Quota / rate limit warning received.',
      'usage.rateLimitTitle': '⚠️ Active Quota / Rate Limit Warnings ({count})',
      'usage.last5h': 'Last 5 Hours',
      'usage.last5hEmpty': 'No usage in the last 5 hours',
      'usage.last5hBadge': '5h quota window',
      'usage.last24h': 'Last 24 Hours',
      'usage.last7d': 'Last 7 Days',
      'usage.activeChat': 'Active Chat',
      'usage.noChatSelected': 'No chat selected',
      'usage.total': 'Total',
      'usage.byProjectTitle': 'Usage by Project',
      'usage.byProjectEmpty': 'No per-project token records yet.',
      'usage.updated': ' • Updated: {time}',
      'usage.note': 'Note: Because the <code>agy</code> CLI does not expose Google\'s cloud quota percentage (%), the 5-hour window shows live actual usage calculated from local Antigravity transcripts.{updated}',

      // Handoff Modal
      'handoff.title': '📋 Hand off to Desktop',
      'handoff.badgeDefault': 'Paste with Cmd+V on Mac',
      'handoff.badgeCopied': '✓ Copied to clipboard — Cmd+V on Mac',
      'handoff.badgeManual': 'Tap the button below to copy',
      'handoff.charCount': '{count} chars',
      'handoff.hint': 'Transfers from iPhone to Mac via Apple Universal Clipboard. Paste into a new Antigravity Desktop chat with {shortcut}.',
      'handoff.textareaAria': 'Desktop handoff text',
      'handoff.copyAgain': '📋 Copy Again',
      'handoff.copyToClipboard': '📋 Copy to Clipboard',
      'handoff.copiedBtn': '✓ Copied',
      'handoff.openChatFirst': 'Open a chat first to hand off',
      'handoff.copiedToast': '📋 Copied for Desktop — paste with Cmd+V on Mac',
      'handoff.manualCopyToast': 'You can select and copy the text manually',
      'handoff.docHeader': '[ZeroG Mobile Session Handoff]',
      'handoff.docProject': 'Project',
      'handoff.docChat': 'Chat',
      'handoff.docUser': 'User',
      'handoff.docAssistant': 'Assistant',
      'handoff.docMedia': '[Media: {names}]',
      'handoff.docMoreFiles': '- ... (+{count} more files)',
      'handoff.docFooter': 'Let\'s continue from where we left off in the mobile session above.',
      'handoff.docSummaryTitle': 'Recent conversation summary:',
      'handoff.docGitTitle': 'Changed Git files:',
      'handoff.docMediaTitle': 'Related media / artifact files:',

      // Rename Modal
      'rename.title': '✏️ Rename Conversation',
      'rename.placeholder': 'Conversation title...',
      'rename.inputAria': 'New conversation title',
      'rename.hint': 'Leave empty and save to restore the original Antigravity title.',
      'rename.updatedToast': 'Conversation title updated',
      'rename.resetToast': 'Restored original title',
      'rename.failed': 'Could not update title',

      // Relative Time
      'time.justNow': 'Just now',
      'time.minAgo': '{n}m',
      'time.hrAgo': '{n}h',
      'time.yesterday': 'Yesterday',
      'time.dayAgo': '{n}d',
    },

    tr: {
      // Common
      'common.close': 'Kapat',
      'common.cancel': 'İptal',
      'common.save': 'Kaydet',
      'common.create': 'Oluştur',
      'common.creating': 'Oluşturuluyor...',
      'common.refresh': 'Yenile',
      'common.loading': 'Yükleniyor...',
      'common.copy': 'Kopyala',
      'common.copied': 'Kopyalandı',
      'common.copyFailed': 'Kopyalanamadı',
      'common.copyUnsupported': 'Kopyalama desteklenmiyor',
      'common.open': 'Aç',
      'common.preview': 'Önizle',
      'common.download': 'İndir',
      'common.downloadOrSave': 'İndir / Kaydet',
      'common.expand': 'Büyüt',
      'common.remove': 'Kaldır',
      'common.clear': 'Temizle',
      'common.stop': 'Durdur',
      'common.send': 'Gönder',
      'common.run': 'Çalıştır',
      'common.select': 'Seç',
      'common.file': 'Dosya',
      'common.image': 'Görsel',
      'common.video': 'Video',
      'common.folder': 'Klasör',
      'common.code': 'kod',
      'common.document': 'Belge',
      'common.media': 'medya',
      'common.mediaCap': 'Medya',
      'common.other': 'Diğer',
      'common.general': 'Genel',
      'common.noData': 'Veri yok',
      'common.openInNewTab': 'Yeni sekmede aç',
      'common.openOrDownloadFile': 'Dosyayı Aç / İndir',
      'common.openOrDownloadPdf': "PDF'yi Aç / İndir",
      'common.errorGeneric': 'Bir hata oluştu.',
      'common.serverError': 'Sunucu hatası ({status})',
      'common.connectionError': 'Bağlantı hatası',
      'common.connectionLost': 'Bağlantı kesildi',
      'common.notSpecified': 'Belirtilmedi',

      // Drawer & Sidebar
      'drawer.aria': 'Sohbetler',
      'drawer.closeAria': 'Menüyü kapat',
      'drawer.openAria': 'Sohbet menüsünü aç',
      'drawer.newChat': 'Yeni Sohbet',
      'drawer.searchPlaceholder': 'Proje veya sohbet ara...',
      'drawer.searchAria': 'Proje veya sohbet ara',
      'drawer.searchClearAria': 'Aramayı temizle',
      'drawer.projectsLabel': 'PROJELER',
      'drawer.newProject': 'Yeni Proje',
      'drawer.newProjectAria': 'Yeni proje oluştur',
      'drawer.loadingProjects': 'Projeler yükleniyor...',
      'drawer.connecting': 'Bağlanıyor...',
      'drawer.refreshChatsAria': 'Sohbetleri yenile',
      'drawer.noProjectsSearch': 'Aramanla eşleşen proje veya sohbet bulunamadı.',
      'drawer.noProjectsEmpty': 'Henüz proje bulunamadı. Yeni Proje ile oluşturabilirsin.',
      'drawer.noChatsYet': 'Henüz sohbet yok',
      'drawer.untitledChat': 'Adsız sohbet',
      'drawer.newChatInProject': '{name} projesinde yeni sohbet',
      'drawer.chatsLoadFailed': 'Sohbetler alınamadı: {message}',
      'drawer.projectsRefreshed': 'Projeler yenilendi',

      // Health status
      'health.connected': 'ZeroG bağlı',
      'health.noCli': 'Sunucu bağlı (CLI yok)',
      'health.offline': 'Bağlantı yok',

      // Topbar
      'topbar.newChat': 'Yeni Sohbet',
      'topbar.chat': 'Sohbet',
      'topbar.renameAria': 'Sohbet başlığını değiştir',
      'topbar.renameTitle': 'Başlığı değiştir',
      'topbar.liveTitle': 'Masaüstü oturumu canlı takip ediliyor',
      'topbar.live': 'Canlı',
      'topbar.handoffAria': 'Masaüstüne Devret',
      'topbar.handoffTitle': 'Masaüstüne Devret (Cmd+V)',
      'topbar.projectPanelAria': 'Proje Paneli',
      'topbar.projectPanelTitle': 'Proje Paneli (Dosyalar, Medya, Git, Terminal)',
      'topbar.settingsAria': 'Ayarlar',
      'topbar.settingsTitle': 'Ayarlar',

      // Settings Popover
      'settings.aria': 'Sohbet ayarları',
      'settings.title': 'Ayarlar',
      'settings.closeAria': 'Ayarları kapat',
      'settings.model': 'Model',
      'settings.projectForNewChats': 'Proje (Yeni sohbetler için)',
      'settings.defaultDir': 'Varsayılan dizin',
      'settings.savedHint': 'Model ve proje seçimi cihazında saklanır.',
      'settings.language': 'Dil',
      'settings.languageAria': 'Dil seçimi',
      'settings.pushTitle': 'Bildirimler (Push)',
      'settings.pushToggleAria': 'Push bildirimlerini aç veya kapat',
      'settings.pushTest': 'Test Bildirimi',
      'settings.handoffBtn': '📋 Masaüstüne Devret',
      'settings.usageBtn': '📊 Kullanım',
      'settings.modelNotFound': 'Model bulunamadı',
      'settings.projectSelected': 'Proje seçildi',

      // Push Notifications
      'push.unsupported': 'Desteklenmiyor',
      'push.busy': 'İşleniyor...',
      'push.on': 'Açık',
      'push.off': 'Kapalı',
      'push.iosHint': 'iOS Safari’de bildirimler için Ana Ekrana Ekle gerekli.',
      'push.browserUnsupported': 'Bu tarayıcı Web Push bildirimlerini desteklemiyor.',
      'push.disabledToast': 'Push bildirimleri kapatıldı',
      'push.deniedHint': 'Bildirim izni verilmedi. Tarayıcı ayarlarından izin verebilirsin.',
      'push.deniedToast': 'Bildirim izni reddedildi',
      'push.vapidFailed': 'VAPID anahtarı alınamadı',
      'push.enabledToast': 'Push bildirimleri açıldı',
      'push.errorToast': 'Bildirim hatası: {message}',
      'push.sending': 'Gönderiliyor...',
      'push.testSent': 'Test bildirimi gönderildi',
      'push.noActiveSub': 'Aktif abonelik bulunamadı',
      'push.testFailed': 'Test bildirimi başarısız: {message}',

      // Empty State & Quick Prompts
      'empty.subtitle': 'Tailscale üzerinden Antigravity oturumlarına doğrudan eriş.',
      'empty.prompt1Label': 'Son git değişikliklerini özetle',
      'empty.prompt1Text': 'Mevcut projedeki son git değişikliklerini özetle.',
      'empty.prompt2Label': 'Proje yapısını incele',
      'empty.prompt2Text': 'Bu projenin klasör yapısını ve temel bileşenlerini kısaca açıkla.',
      'empty.prompt3Label': 'Servis durumunu kontrol et',
      'empty.prompt3Text': 'Çalışan servisleri ve açık portları kontrol et.',
      'empty.configProject': 'Proje',
      'empty.configModel': 'Model',
      'empty.configEffort': 'Effort',
      'empty.configMode': 'Mod',

      // Composer
      'composer.scrollBottomAria': 'En alta in',
      'composer.working': 'Çalışıyor...',
      'composer.slashMenuAria': 'Hızlı komutlar',
      'composer.modelPickerAria': 'Model seçici',
      'composer.queueBarAria': 'Kuyruktaki mesajlar',
      'composer.activeModelTitle': 'Aktif modeli değiştir',
      'composer.activeModelTitleFull': 'Model: {model} — değiştirmek için dokun',
      'composer.modelSelect': 'Model seç',
      'composer.modelLoading': 'Model...',
      'composer.effortAria': 'Düşünme çabası',
      'composer.effortLabel': 'Effort',
      'composer.modeAria': 'Çalışma modu',
      'composer.modeLabel': 'Mod',
      'composer.attachmentsAria': 'Ekli dosyalar',
      'composer.attachAria': 'Fotoğraf veya dosya ekle',
      'composer.attachTitle': 'Dosya / Fotoğraf Ekle',
      'composer.slashAria': 'Hızlı komutlar',
      'composer.slashTitle': 'Hızlı Komutlar (/)',
      'composer.inputPlaceholder': 'Mesaj yaz...',
      'composer.inputAria': 'Mesaj yaz',
      'composer.stopAria': 'Durdur',
      'composer.stopTitle': 'Durdur',
      'composer.sendAria': 'Gönder',
      'composer.sendTitle': 'Gönder',
      'composer.queueSend': 'Kuyruğa ekle',
      'composer.attachUploading': 'Dosyalar yükleniyor, lütfen bekle...',
      'composer.attachDefaultPrompt': 'Ekli dosyaları incele.',
      'composer.attachRemoveAria': 'Dosyayı kaldır',
      'composer.uploadFailed': 'Yükleme başarısız ({status})',
      'composer.fileUploadError': 'Dosya yüklenemedi: {message}',
      'composer.queuedToast': 'Mesaj kuyruğa eklendi',
      'composer.queueBadge': 'Kuyrukta',
      'composer.queueSendNow': 'Şimdi Gönder',
      'composer.queueRemoveAria': 'Kuyruktan kaldır',

      // Model Picker
      'modelPicker.title': 'Model Seçici',
      'modelPicker.closeAria': 'Model seçiciyi kapat',
      'modelPicker.loading': 'Modeller yükleniyor...',
      'modelPicker.empty': 'Kullanılabilir model bulunamadı.',

      // Slash Commands
      'slash.plan': 'Önce adım adım plan çıkar',
      'slash.swarm': 'Paralel ajan ekibiyle çöz',
      'slash.grillMe': 'Soru-cevapla tasarımı netleştir',
      'slash.compact': 'Sohbet bağlamını özetle',
      'slash.goal': 'Uzun soluklu hedef odaklı çalıştır',
      'slash.boost': 'Derin analiz ve çoklu doğrulama',
      'slash.learn': 'Bu çözümü kalıcı kural olarak öğren',

      // Messages & Streaming
      'chat.loading': 'Sohbet yükleniyor...',
      'chat.loadFailed': 'Sohbet yüklenemedi: {message}',
      'chat.loadOlder': '↑ Daha eski mesajları yükle',
      'chat.loadOlderFailed': 'Eski mesajlar alınamadı: {message}',
      'chat.newChatToast': 'Yeni sohbet',
      'chat.newChatInProjectToast': 'Yeni sohbet: {name}',
      'chat.thinking': 'Düşünce',
      'chat.toolCount': '{count} araç',
      'chat.toolSingle': 'araç',
      'chat.thinkingTools': 'Düşünce / Araçlar',
      'chat.copyMsgAria': 'Mesajı kopyala',
      'chat.reuseMsgAria': 'Mesaj kutusuna al',
      'chat.reuseLabel': 'Kutuya Al',
      'chat.retryBtn': '↻ Tekrar Dene',
      'chat.waitActiveResponse': 'Önce çalışan yanıtın bitmesini bekle.',
      'chat.responseDone': 'Yanıt tamamlandı.',
      'chat.stopped': 'Durduruldu.',
      'chat.responseStopped': 'Yanıt durduruldu.',
      'chat.responseStoppedToast': 'Yanıt durduruldu',
      'chat.requestFailed': 'İstek başarısız ({status})',
      'chat.requestStartFailed': 'İstek başlatılamadı.',
      'chat.reconnecting': 'Bağlantı yeniden kuruluyor...',
      'chat.liveWaitingPerm': '🔐 Onay bekleniyor: {title}',
      'chat.liveRunningTool': 'Çalışıyor: {tool}...',
      'chat.liveThinking': 'Düşünüyor...',

      // Permission Approval
      'perm.allowOnce': 'İzin Ver (1 Kez)',
      'perm.allowAlways': 'Her Zaman İzin Ver',
      'perm.rejectOnce': 'Reddet',
      'perm.rejectAlways': 'Her Zaman Reddet',
      'perm.cancelAction': 'İptal Et',
      'perm.badge': '🔐 Onay Gerekli',
      'perm.defaultTitle': 'İşlem izni gerekli',
      'perm.shortTitle': 'İşlem izni',
      'perm.approvedToast': 'Onay gönderildi, devam ediliyor...',
      'perm.rejectedToast': 'İşlem reddedildi',
      'perm.sendFailed': 'Onay gönderilemedi: {message}',

      // Right Panel
      'panel.aria': 'Proje Paneli',
      'panel.title': 'Proje Paneli',
      'panel.selectProjectAria': 'Proje seç',
      'panel.selectProjectPlaceholder': 'Proje seç...',
      'panel.noProjectFound': 'Proje bulunamadı',
      'panel.closeAria': 'Paneli kapat',
      'panel.tabsAria': 'Panel sekmeleri',
      'panel.tabFiles': 'Dosyalar',
      'panel.tabMedia': 'Medya',
      'panel.tabGit': 'Git',
      'panel.tabTerminal': 'Terminal',
      'panel.projectToast': 'Proje: {name}',
      'panel.noActiveProject': 'Aktif proje seçili değil',

      // Files Tab
      'files.upAria': 'Üst klasöre çık',
      'files.upTitle': 'Üst klasör (..)',
      'files.breadcrumbAria': 'Klasör yolu',
      'files.refreshAria': 'Dosyaları yenile',
      'files.selectProject': 'Dosyaları görmek için bir proje seç.',
      'files.noProjectSelected': 'Proje seçili değil',
      'files.loading': 'Dosyalar yükleniyor...',
      'files.emptyFolder': 'Bu klasör boş.',
      'files.loadFailed': 'Dosyalar alınamadı.',
      'files.refreshed': 'Dosyalar yenilendi',

      // Media Tab
      'media.summaryDefault': 'Sohbet & proje medyaları',
      'media.summaryCounts': '{ws} • {chat} sohbet, {proj} proje',
      'media.refreshAria': 'Medyaları yenile',
      'media.chatArtifactsTitle': 'Sohbet Çıktıları',
      'media.chatArtifactsEmpty': 'Bu sohbette henüz medya veya dosya yok.',
      'media.projectMediaTitle': 'Proje Medyaları',
      'media.projectMediaSelect': 'Proje medyalarını görmek için bir proje seç.',
      'media.projectMediaScanning': 'Proje medyaları taranıyor...',
      'media.projectMediaEmpty': 'Bu projede video veya görsel bulunamadı.',
      'media.projectMediaFailed': 'Proje medyaları alınamadı.',
      'media.videosSection': 'Videolar ({count})',
      'media.imagesSection': 'Görseller ({count})',
      'media.docsSection': 'Belgeler ve Dosyalar ({count})',
      'media.noProject': 'Proje yok',
      'media.refreshed': 'Medyalar yenilendi',

      // Git Tab
      'git.subtitleDefault': 'Aktif proje durumu',
      'git.refreshAria': 'Git durumunu yenile',
      'git.loading': 'Git durumu yükleniyor...',
      'git.selectProject': 'Git durumunu görmek için bir proje seç.',
      'git.notRepo': 'Bu proje bir Git deposu değil.',
      'git.changesCount': '{ws} • {count} değişiklik',
      'git.cleanTree': 'Çalışma dizini temiz. Değişiklik yok.',
      'git.diffEmpty': 'Görünecek diff yok.',
      'git.diffTruncated': 'Diff çok uzun olduğu için kısaltıldı.',
      'git.diffLoading': 'Diff yükleniyor...',
      'git.refreshed': 'Git durumu yenilendi',

      // Terminal Tab
      'terminal.clearTitle': 'Çıktıyı temizle',
      'terminal.placeholderOutput': 'Komut çalıştırmak için aşağıya yaz veya hazır bir komut seç.',
      'terminal.outputCleared': 'Çıktı temizlendi.',
      'terminal.quickChipsAria': 'Hızlı komutlar',
      'terminal.inputPlaceholder': 'Komut yaz...',
      'terminal.stdinPlaceholder': 'Girdi yaz (Enter gönderir)...',
      'terminal.inputAria': 'Terminal komutu',
      'terminal.chipEnterTitle': 'Enter gönder',
      'terminal.chipYTitle': 'y + Enter gönder',
      'terminal.chipNTitle': 'n + Enter gönder',
      'terminal.chipUpTitle': 'Yukarı ok',
      'terminal.chipDownTitle': 'Aşağı ok',
      'terminal.chipCtrlCTitle': 'Ctrl+C (Kes)',
      'terminal.chipCtrlDTitle': 'Ctrl+D (EOF)',
      'terminal.chipRecentTitle': 'Son komut',
      'terminal.noRunningCmd': 'Girdi göndermek için çalışan bir komut yok.',
      'terminal.stdinFailed': 'Girdi gönderilemedi',
      'terminal.stdinError': 'Terminal girdisi gönderilemedi.',
      'terminal.error': 'Terminal hatası',
      'terminal.badgeError': 'hata',
      'terminal.badgeDone': 'bitti',
      'terminal.badgeRunning': 'çalışıyor',
      'terminal.badgeStopped': 'durduruldu',
      'terminal.reconnectFailed': 'Akışa yeniden bağlanılamadı ({status})',
      'terminal.stoppedLog': '\n[Durduruldu]\n',
      'terminal.errorPrefix': '[Hata]',
      'terminal.stopFirst': 'Önce çalışan komutu durdur.',
      'terminal.selectProjectFirst': 'Terminal için önce bir proje seç.',
      'terminal.startFailed': 'Komut başlatılamadı ({status})',

      // Modals (Video, Lightbox, Doc)
      'modal.videoAria': 'Video oynatıcı',
      'modal.videoDownloadAria': 'Videoyu indir veya kaydet',
      'modal.videoOpenFailed': 'Video açılamadı',
      'modal.lightboxAria': 'Görsel önizleme',
      'modal.lightboxDownloadAria': 'Görseli indir veya kaydet',
      'modal.imageOpenFailed': 'Görsel açılamadı',
      'modal.downloadMissing': 'İndirilecek dosya bulunamadı',
      'modal.downloadInProgress': 'İndirme zaten devam ediyor...',
      'modal.downloadPreparing': 'Hazırlanıyor: {name}',
      'modal.downloaded': 'İndirildi: {name}',
      'modal.downloadError': 'İndirme hatası: {message}',
      'modal.docAria': 'Dosya önizleme',
      'modal.fileOpenFailed': 'Dosya açılamadı',
      'modal.fileLoading': 'Dosya yükleniyor...',
      'modal.fileReadFailed': 'Dosya okunamadı ({status})',
      'modal.pdfLabel': 'PDF belgesi',
      'modal.binaryLabel': 'İkili (binary) dosya',
      'modal.cannotPreviewText': '{label} metin olarak önizlenemiyor.',
      'modal.pdfCannotPreview': 'PDF belgesi metin olarak önizlenemiyor.',
      'modal.binaryCannotPreview': 'İkili (binary) dosya metin olarak önizlenemiyor.',
      'modal.binaryCannotPreviewSize': 'İkili (binary) dosya metin olarak önizlenemiyor{size}.',
      'modal.truncated300': 'Dosya büyük olduğu için ilk 300 KB gösteriliyor.',
      'modal.truncated200': 'Dosya büyük olduğu için ilk 200 KB gösteriliyor.',

      // New Project Modal
      'newProject.title': 'Yeni Proje',
      'newProject.folderName': 'Proje klasör adı',
      'newProject.placeholder': 'yeni_proje_adi',
      'newProject.pathPreview': '~/projects/apps/{name}',
      'newProject.namePlaceholderToken': '<ad>',
      'newProject.existsError': 'Bu isimde bir proje zaten mevcut.',
      'newProject.invalidNameError': 'Geçersiz proje adı. Sadece harf, rakam, tire (-), alt çizgi (_) ve nokta (.) kullanabilirsin.',
      'newProject.createFailed': 'Proje oluşturulamadı. Lütfen tekrar dene.',
      'newProject.emptyNameError': 'Lütfen bir proje adı gir.',
      'newProject.createdToast': 'Proje oluşturuldu: {name}',
      'newProject.serverUnreachable': 'Sunucuya ulaşılamadı. Lütfen tekrar dene.',

      // Usage Modal
      'usage.title': '📊 Token Kullanımı',
      'usage.loading': 'Kullanım verileri yükleniyor...',
      'usage.loadFailed': 'Kullanım verileri alınamadı: {message}',
      'usage.turns': '{count} tur',
      'usage.chats': '{count} sohbet',
      'usage.input': 'Giriş',
      'usage.output': 'Çıkış',
      'usage.cache': 'Önbellek',
      'usage.cacheShort': 'önbellek %{rate}',
      'usage.reset': 'Sıfırlanma: {time}',
      'usage.rateLimitDefaultMsg': 'Kota / hız limiti uyarısı alındı.',
      'usage.rateLimitTitle': '⚠️ Aktif Kota / Hız Limiti Uyarıları ({count})',
      'usage.last5h': 'Son 5 Saat',
      'usage.last5hEmpty': 'Son 5 saatte kullanım yok',
      'usage.last5hBadge': '5 sa kota penceresi',
      'usage.last24h': 'Son 24 Saat',
      'usage.last7d': 'Son 7 Gün',
      'usage.activeChat': 'Aktif Sohbet',
      'usage.noChatSelected': 'Sohbet seçili değil',
      'usage.total': 'Toplam',
      'usage.byProjectTitle': 'Proje Bazlı Kullanım',
      'usage.byProjectEmpty': 'Henüz proje bazlı token kaydı yok.',
      'usage.updated': ' • Güncelleme: {time}',
      'usage.note': 'Not: <code>agy</code> CLI, Google’ın bulut kota yüzdesini (%) dışa açmadığı için 5 saatlik pencere yerel Antigravity transkriptlerinden hesaplanan canlı gerçek kullanımı gösterir.{updated}',

      // Handoff Modal
      'handoff.title': '📋 Masaüstüne Devret',
      'handoff.badgeDefault': "Mac'te Cmd+V ile yapıştır",
      'handoff.badgeCopied': "✓ Panoya kopyalandı — Mac'te Cmd+V",
      'handoff.badgeManual': 'Kopyalamak için aşağıdaki butona dokun',
      'handoff.charCount': '{count} karakter',
      'handoff.hint': "Apple Evrensel Pano ile iPhone'dan Mac'e aktarılır. Antigravity Masaüstü'nde yeni sohbete {shortcut} ile yapıştırabilirsin.",
      'handoff.textareaAria': 'Masaüstü devir metni',
      'handoff.copyAgain': '📋 Tekrar Kopyala',
      'handoff.copyToClipboard': '📋 Panoya Kopyala',
      'handoff.copiedBtn': '✓ Kopyalandı',
      'handoff.openChatFirst': 'Devretmek için önce bir sohbet aç',
      'handoff.copiedToast': "📋 Masaüstü için kopyalandı — Mac'te Cmd+V ile yapıştır",
      'handoff.manualCopyToast': 'Metni seçip manuel kopyalayabilirsin',
      'handoff.docHeader': '[ZeroG Mobil Oturum Devri]',
      'handoff.docProject': 'Proje',
      'handoff.docChat': 'Sohbet',
      'handoff.docUser': 'Kullanıcı',
      'handoff.docAssistant': 'Asistan',
      'handoff.docMedia': '[Medya: {names}]',
      'handoff.docMoreFiles': '- ... (+{count} dosya daha)',
      'handoff.docFooter': 'Yukarıdaki mobil oturumdan kaldığımız yerden devam edelim.',
      'handoff.docSummaryTitle': 'Son konuşma özeti:',
      'handoff.docGitTitle': 'Değişen Git dosyaları:',
      'handoff.docMediaTitle': 'İlgili medya / artifact dosyaları:',

      // Rename Modal
      'rename.title': '✏️ Sohbet Başlığını Değiştir',
      'rename.placeholder': 'Sohbet başlığı...',
      'rename.inputAria': 'Yeni sohbet başlığı',
      'rename.hint': 'Boş bırakıp kaydedersen orijinal Antigravity başlığına döner.',
      'rename.updatedToast': 'Sohbet başlığı güncellendi',
      'rename.resetToast': 'Orijinal başlığa dönüldü',
      'rename.failed': 'Başlık güncellenemedi',

      // Relative Time
      'time.justNow': 'Az önce',
      'time.minAgo': '{n} dk',
      'time.hrAgo': '{n} sa',
      'time.yesterday': 'Dün',
      'time.dayAgo': '{n} gün',
    },
  };

  function detectInitialLang() {
    try {
      const saved = global.localStorage && global.localStorage.getItem(STORAGE_KEY);
      if (saved && SUPPORTED_LANGS.has(saved.toLowerCase())) {
        return saved.toLowerCase();
      }
    } catch {
      // ignore storage errors
    }
    const navLang =
      typeof navigator !== 'undefined' && typeof navigator.language === 'string'
        ? navigator.language.toLowerCase()
        : '';
    return navLang.startsWith('tr') ? 'tr' : 'en';
  }

  let currentLang = detectInitialLang();

  function t(key, vars) {
    const dict = DICTS[currentLang] || DICTS.en;
    let text = Object.prototype.hasOwnProperty.call(dict, key)
      ? dict[key]
      : Object.prototype.hasOwnProperty.call(DICTS.en, key)
        ? DICTS.en[key]
        : key;
    if (vars && typeof vars === 'object') {
      text = String(text).replace(/\{(\w+)\}/g, (match, name) =>
        Object.prototype.hasOwnProperty.call(vars, name) ? String(vars[name]) : match
      );
    }
    return text;
  }

  function getLang() {
    return currentLang;
  }

  function getLocale() {
    return currentLang === 'tr' ? 'tr-TR' : 'en-US';
  }

  function applyDomTranslations(root) {
    const scope = root || (typeof document !== 'undefined' ? document : null);
    if (!scope) return;

    if (typeof document !== 'undefined' && document.documentElement) {
      document.documentElement.lang = currentLang;
    }

    const textNodes = scope.querySelectorAll('[data-i18n]');
    for (const node of textNodes) {
      const key = node.getAttribute('data-i18n');
      if (key) node.textContent = t(key);
    }

    const strongNodes = scope.querySelectorAll('[data-i18n-strong]');
    for (const node of strongNodes) {
      const key = node.getAttribute('data-i18n-strong');
      if (!key) continue;
      const doc = node.ownerDocument || document;
      const parts = String(t(key)).split('{shortcut}');
      const children = [];
      parts.forEach((part, index) => {
        if (part) children.push(doc.createTextNode(part));
        if (index < parts.length - 1) {
          const strong = doc.createElement('strong');
          strong.textContent = 'Cmd+V';
          children.push(strong);
        }
      });
      node.replaceChildren(...children);
    }

    const placeholderNodes = scope.querySelectorAll('[data-i18n-placeholder]');
    for (const node of placeholderNodes) {
      const key = node.getAttribute('data-i18n-placeholder');
      if (key) node.placeholder = t(key);
    }

    const titleNodes = scope.querySelectorAll('[data-i18n-title]');
    for (const node of titleNodes) {
      const key = node.getAttribute('data-i18n-title');
      if (key) node.title = t(key);
    }

    const ariaNodes = scope.querySelectorAll('[data-i18n-aria]');
    for (const node of ariaNodes) {
      const key = node.getAttribute('data-i18n-aria');
      if (key) node.setAttribute('aria-label', t(key));
    }

    const promptNodes = scope.querySelectorAll('[data-i18n-prompt]');
    for (const node of promptNodes) {
      const key = node.getAttribute('data-i18n-prompt');
      if (key) node.dataset.prompt = t(key);
    }
  }

  function setLang(lang) {
    const normalized = String(lang || '').toLowerCase();
    const next = SUPPORTED_LANGS.has(normalized) ? normalized : 'en';
    currentLang = next;
    try {
      if (global.localStorage) {
        global.localStorage.setItem(STORAGE_KEY, next);
      }
    } catch {
      // ignore storage errors
    }
    applyDomTranslations();
    if (typeof global.dispatchEvent === 'function' && typeof CustomEvent === 'function') {
      global.dispatchEvent(new CustomEvent('zerog:langchange', { detail: { lang: next } }));
    }
    return next;
  }

  global.ZeroGi18n = {
    t,
    getLang,
    setLang,
    getLocale,
    applyDomTranslations,
  };

  if (typeof document !== 'undefined') {
    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', () => applyDomTranslations());
    } else {
      applyDomTranslations();
    }
  }
})(typeof window !== 'undefined' ? window : globalThis);
