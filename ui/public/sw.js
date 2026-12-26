// Service worker: shows the "machine is done" push, even when the page is closed.
// The message is { title, body, url }, sent by api/internal/push.
self.addEventListener('push', (event) => {
  const { title, body, url } = event.data.json()
  event.waitUntil(self.registration.showNotification(title, { body, data: url, vibrate: [300, 150, 300] }))
})

// Tapping the notification goes back to the machine's page.
self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const url = new URL(event.notification.data, self.location.origin).href
  event.waitUntil(
    self.clients.matchAll({ type: 'window' }).then((pages) => {
      const page = pages.find((p) => p.url === url)
      return page ? page.focus() : self.clients.openWindow(url)
    })
  )
})
