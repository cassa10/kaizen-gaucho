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
  shell: {
    nav: "Principal",
    inbox: "Inbox",
    today: "Hoy",
    kanban: "Kanban",
    projects: "Proyectos",
    guide: "Guía Kaizen",
    capture: "+ Capturar",
    captureFab: "Capturar",
  },
  inbox: {
    title: "Inbox",
    count: (n: number) => {
      if (n === 0) return "Nada pendiente por ahora.";
      return n === 1 ? "1 pendiente" : `${String(n)} pendientes`;
    },
    loading: "Cargando tu Inbox…",
    loadError: "No pudimos cargar el Inbox por ahora. Volvé a intentarlo en un momento.",
    capturePlaceholder: "¿Qué tenés en la cabeza?",
    captureForm: "Capturar",
    save: "Guardar",
    saving: "Guardando…",
    decisionTitle: "¿Qué hacemos con esto?",
    decisionEmpty: "Elegí un ítem para decidir qué hacemos con él.",
    close: "Cerrar",
    outcomes: {
      done_now: "Hecho ahora",
      next_action: "Próxima acción",
      project: "Crear proyecto",
      reminder: "Recordatorio",
      discarded: "Descartar",
    },
    contextLabel: "Contexto",
    contextPlaceholder: "Elegí un contexto",
    projectStatusLabel: "Estado",
    projectStatus: { active: "Activo", future: "Bolsa" },
    dateLabel: "Fecha",
    timeLabel: "Hora",
    timezoneHint: (zone: string, offset?: string) =>
      offset ? `Hora de ${zone} (UTC${offset})` : `Hora de ${zone}`,
    discardQuestion: "¿Descartar este ítem?",
    discard: "Descartar",
    cancel: "Cancelar",
    errors: {
      save: "No pudimos guardar. Probá de nuevo.",
      processed: "Este ítem ya se procesó.",
      invalid: "Revisá los datos y probá de nuevo.",
      contexts: "No pudimos cargar tus contextos. Volvé a intentarlo en un momento.",
      contextGone: "Ese contexto ya no existe. Elegí otro.",
      timezone: "No pudimos leer la zona horaria de tu cuenta. Volvé a intentarlo en un momento.",
    },
  },
} as const;
