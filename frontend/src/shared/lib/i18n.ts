export const strings = {
  appName: "Kaizen Gaucho",
  session: {
    loading: "Cargando tu sesión…",
    unavailable: "No pudimos cargar tu sesión por ahora. Volvé a intentarlo en un momento.",
    retry: "Reintentar",
    logout: "Cerrar sesión",
    logoutError: "No pudimos cerrar la sesión. Probá de nuevo en un momento.",
  },
  login: {
    intro: "Entrá con tu email y tu contraseña para ver tu espacio.",
    emailLabel: "Email",
    passwordLabel: "Contraseña",
    submit: "Entrar",
    submitting: "Entrando…",
    errors: {
      invalid:
        "No pudimos entrar con esos datos. Revisá el email y la contraseña, y probá de nuevo.",
      rateLimited: "Hubo varios intentos seguidos. Esperá unos minutos y volvé a probar.",
      unavailable: "No pudimos conectarnos en este momento. Volvé a intentarlo en un rato.",
    },
  },
  home: {
    loadingGreeting: "Preparando tu espacio…",
    greetingError: "No pudimos cargar tus datos por ahora. Volvé a intentarlo en un momento.",
    greeting: (name: string) => `Hola, ${name}. Qué bueno verte por acá.`,
  },
  health: {
    loading: "Consultando la versión de la API…",
    error: "Por ahora no podemos consultar la versión de la API. Volvé a intentarlo en un momento.",
    version: (version: string) => `Versión de la API: ${version}`,
  },
  notFound: {
    title: "No encontramos esta página",
    backHome: "Volver al inicio",
  },
} as const;
