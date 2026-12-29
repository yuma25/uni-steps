import { useState, useCallback } from 'react';
import { notificationApi } from '../api/endpoints';
import { extractErrorMessage } from '../api/client';

function urlBase64ToUint8Array(base64String: string): Uint8Array {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const rawData = window.atob(base64);
  const outputArray = new Uint8Array(rawData.length);
  for (let i = 0; i < rawData.length; ++i) {
    outputArray[i] = rawData.charCodeAt(i);
  }
  return outputArray;
}

export function useWebPush(onUpdated?: () => void) {
  const [permission, setPermission] = useState<NotificationPermission>(
    typeof Notification !== 'undefined' ? Notification.permission : 'default'
  );
  const [busy, setBusy] = useState(false);

  const enableNotifications = useCallback(async (): Promise<{ ok: boolean; message: string }> => {
    if (typeof Notification === 'undefined' || !('serviceWorker' in navigator)) {
      return {
        ok: false,
        message: 'このブラウザは Web Push に対応していません（iOS はホーム画面に追加してご利用ください）',
      };
    }

    setBusy(true);
    try {
      const perm = await Notification.requestPermission();
      setPermission(perm);
      if (perm !== 'granted') {
        return { ok: false, message: '通知の許可が得られませんでした' };
      }

      let reg = await navigator.serviceWorker.getRegistration();
      if (!reg) {
        reg = await navigator.serviceWorker.register('/sw.js');
      }
      const readyReg = await navigator.serviceWorker.ready;

      const existing = await readyReg.pushManager.getSubscription();
      if (existing) {
        // この端末の古い endpoint のみ DB から先に削除し，他端末の購読は残す
        await notificationApi.unsubscribe(existing.endpoint).catch(() => {});
        await existing.unsubscribe();
      }

      const vapidPublicKey = await notificationApi.getVapidPublicKey();
      if (!vapidPublicKey) {
        return { ok: false, message: 'サーバー側に VAPID 公開鍵が設定されていません' };
      }

      const subscription = await readyReg.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: urlBase64ToUint8Array(vapidPublicKey) as unknown as BufferSource,
      });

      await notificationApi.subscribe(subscription);
      onUpdated?.();
      return { ok: true, message: 'この端末のプッシュ通知を有効にしました' };
    } catch (err) {
      return { ok: false, message: extractErrorMessage(err, '通知の登録に失敗しました') };
    } finally {
      setBusy(false);
    }
  }, [onUpdated]);

  const disableNotifications = useCallback(async (): Promise<{ ok: boolean; message: string }> => {
    if (!('serviceWorker' in navigator)) {
      return { ok: false, message: 'このブラウザは Service Worker に対応していません' };
    }
    setBusy(true);
    try {
      const reg = await navigator.serviceWorker.getRegistration();
      if (reg) {
        const existing = await reg.pushManager.getSubscription();
        if (existing) {
          await notificationApi.unsubscribe(existing.endpoint).catch(() => {});
          await existing.unsubscribe();
        }
      }
      onUpdated?.();
      return { ok: true, message: 'この端末のプッシュ通知をオフにしました（他端末の設定は維持されます）' };
    } catch (err) {
      return { ok: false, message: extractErrorMessage(err, '通知の解除に失敗しました') };
    } finally {
      setBusy(false);
    }
  }, [onUpdated]);

  const sendTestNotification = useCallback(
    async (groupId?: string, aiCharacter?: string): Promise<{ ok: boolean; message: string }> => {
      setBusy(true);
      try {
        const res = await notificationApi.sendTest(groupId, aiCharacter);
        return {
          ok: res.sent_count > 0,
          message: `送信完了（成功 ${res.sent_count} 端末 / 失敗 ${res.failed_count} 端末）`,
        };
      } catch (err) {
        return { ok: false, message: extractErrorMessage(err, 'テスト通知の送信に失敗しました') };
      } finally {
        setBusy(false);
      }
    },
    []
  );

  return {
    permission,
    busy,
    enableNotifications,
    disableNotifications,
    sendTestNotification,
  };
}
