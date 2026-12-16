/* ZeroG Service Worker — Web Push Notifications */

self.addEventListener('install', (event) => {
  event.waitUntil(self.skipWaiting());
});

self.addEventListener('activate', (event) => {
  event.waitUntil(self.clients.claim());
});

self.addEventListener('push', (event) => {
  let title = 'ZeroG';
  let body = 'New notification';
  let url = '/';
  let conversationId = '';

  if (event.data) {
    try {
      const data = event.data.json();
      if (data && typeof data === 'object') {
        if (typeof data.title === 'string' && data.title.trim()) {
          title = data.title.trim();
        }
        if (typeof data.body === 'string' && data.body.trim()) {
          body = data.body.trim();
        }
        if (typeof data.conversationId === 'string' && data.conversationId.trim()) {
          conversationId = data.conversationId.trim();
        }
        if (typeof data.url === 'string' && data.url.trim()) {
          url = data.url.trim();
        } else if (conversationId) {
          url = `/#c=${encodeURIComponent(conversationId)}`;
        }
      }
    } catch {
      try {
        const text = event.data.text();
        if (text && text.trim()) {
          body = text.trim();
        }
      } catch {
        // use defaults
      }
    }
  }

  event.waitUntil(
    self.registration.showNotification(title, {
      body,
      icon: '/icon.svg',
      badge: '/icon.svg',
      tag: conversationId ? `zerog-${conversationId}` : 'zerog',
      data: { url, conversationId },
    })
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const data = event.notification.data || {};
  const conversationId = typeof data.conversationId === 'string' ? data.conversationId : '';
  const targetUrl = data.url || (conversationId ? `/#c=${encodeURIComponent(conversationId)}` : '/');

  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clientList) => {
      for (const client of clientList) {
        if ('focus' in client) {
          if (conversationId) {
            client.postMessage({
              type: 'open-conversation',
              conversationId,
              url: targetUrl,
            });
          }
          return client.focus();
        }
      }
      if (self.clients.openWindow) {
        return self.clients.openWindow(targetUrl);
      }
      return undefined;
    })
  );
});
