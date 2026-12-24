import { notifyManager } from "@tanstack/react-query";

/**
 * Demora `ms` las notificaciones de la caché, para que el cambio de la lista salga después del próximo cuadro.
 * Devuelve la función que las restablece: cancela las que quedaron pendientes. Si siguieran vivas, correrían después de que el test termine y jsdom se desmonte, y React tiraría "window is not defined".
 */
export function delayNotifications(ms: number) {
  const pending = new Set<ReturnType<typeof setTimeout>>();
  notifyManager.setScheduler((callback) => {
    const timer = setTimeout(() => {
      pending.delete(timer);
      callback();
    }, ms);
    pending.add(timer);
  });
  return () => {
    for (const timer of pending) clearTimeout(timer);
    pending.clear();
    notifyManager.setScheduler((callback) => setTimeout(callback, 0));
  };
}
