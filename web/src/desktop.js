const runtime = window.mygo;
export const isDesktop = typeof runtime?.call === "function";

export function desktop(method, ...args) {
  return runtime.call(`Desktop.${method}`, ...args);
}

export function copyAddress(address) {
  if (isDesktop) return desktop("Copy", address);
  return navigator.clipboard.writeText(address);
}

export function showError(error) {
  return error?.message || String(error);
}
