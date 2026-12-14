// The console's front end: a single-page app served by the Go server.
//
// It talks to /api and holds no logic the server does not have: every list is what
// the cluster said to this person, and every write carries their session cookie.
export default defineNuxtConfig({
  // no SSR: the server owns the session cookie and the identity provider owns the
  // login page, so there is nothing for a server-side renderer to do here
  ssr: false,
  devtools: { enabled: false },
  css: [
    'bootstrap/dist/css/bootstrap.min.css',
    'bootstrap-icons/font/bootstrap-icons.min.css',
    'admin-lte/dist/css/adminlte.min.css',
    '~/assets/console.css',
  ],
  app: {
    head: {
      title: 'chainee',
      meta: [{ name: 'viewport', content: 'width=device-width, initial-scale=1' }],
    },
  },
})
