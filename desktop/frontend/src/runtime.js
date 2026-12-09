import { invoke as tauriInvoke, isTauri } from '@tauri-apps/api/core';
import { listen as tauriListen } from '@tauri-apps/api/event';

export const mac = typeof window.mygo?.call === 'function';
export const isDesktop = () => mac || isTauri();
// WebKit's custom scheme can provide getRandomValues without randomUUID.
export function uuid() {
  if (crypto.randomUUID) return crypto.randomUUID();
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 15) | 64;
  bytes[8] = (bytes[8] & 63) | 128;
  const hex = Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('');
  return [hex.slice(0,8),hex.slice(8,12),hex.slice(12,16),hex.slice(16,20),hex.slice(20)].join('-');
}
const policyKey = 'geekoctunnel.mac.connectionPolicy';
function preferences() {
  let policy;
  try { policy = JSON.parse(localStorage.getItem(policyKey)); } catch { /* Use defaults for damaged settings. */ }
  return { closeBehavior:'exit', trayAvailable:false, minimizeToTray:false, lightweightMode:false,
    lightweightDelaySeconds:60, autoReconnect:policy?.autoReconnect !== false, ignoreCertificateErrors:policy?.ignoreCertificateErrors === true };
}
export async function invoke(command,args={}) {
  if (!mac) return tauriInvoke(command,args);
  const call = (method,...values) => window.mygo.call(`Desktop.${method}`,...values);
  try {
    switch(command) {
      case 'desktop_request': return JSON.parse(await call('Profiles',JSON.stringify(args.request)));
      case 'desktop_preferences': return preferences();
      case 'desktop_save_preferences': {
        const {autoReconnect,ignoreCertificateErrors} = args.preferences;
        localStorage.setItem(policyKey,JSON.stringify({autoReconnect,ignoreCertificateErrors}));
        return preferences();
      }
      case 'vpn_start': {
        const p=preferences();
        return await call('Start',args.sessionId,args.profileId,args.promptLogin,p.autoReconnect,p.ignoreCertificateErrors);
      }
      case 'vpn_send': return await call('Send',JSON.stringify(args.request));
      case 'export': return await call('Export');
      case 'vpn_clear_log': return;
      case 'vpn_snapshot': return []; // One WebView lives for the whole app session.
      default: throw 'unsupported_operation';
    }
  } catch(error) { throw error.message || error; }
}
export function listen(name,handler) {
  if(!mac) return tauriListen(name,handler);
  return Promise.resolve(name==='vpn-event' ? window.mygo.on(name,payload=>handler({payload:JSON.parse(payload)})) : ()=>{});
}
