// Tipa las variables VITE_* que lee el código; sin esto import.meta.env.* es `any`.
interface ImportMetaEnv {
  readonly VITE_GUIDE_URL?: string;
}
