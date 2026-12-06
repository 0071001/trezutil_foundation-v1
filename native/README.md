# Trezutil for iOS and Android

The web app (`web/frontend`) in a native shell (Capacitor 9). The design is the web mobile layout, unchanged.

## Build (Android)
Needs Node 24+, JDK 21, Android SDK platform 37 + build-tools 37.
```
cd web/frontend && VITE_API_BASE_URL=https://trezutil.com/api/v1 pnpm build
cd ../../native && npm ci && npx cap sync
cd android && ./gradlew assembleDebug      # app/build/outputs/apk/debug/app-debug.apk
```
Store release: `./gradlew bundleRelease` with a signing key (keep it out of git).

## iOS
`npx cap sync ios`, then open `ios/App` in Xcode on a Mac (or a macOS CI runner) and archive. Needs an Apple Developer account.

## Server requirement
The app's origin is `https://localhost` (Android) and `capacitor://localhost` (iOS). Add both to
`CORS_ALLOWED_ORIGINS` on the gateway, otherwise every API call is refused by the WebView.

## Differences from the web
- Google sign-in is hidden (Google refuses embedded views); phone-number sign-in only.
- `web/frontend/src/lib/nativeInit.ts` (loaded only in the shell): back button, status bar follows the theme, splash hidden once ready, external links open in the system browser, speech recognition backed by the phone's recogniser (same object the browser offers).
- Icons and splash: `native/assets/` -> `npx capacitor-assets generate --ios --android`.

## Verified / not yet
Verified on an Android 14 emulator against production: content loads, chat answers, menu, back button. Not yet: a real phone, the mic on a real device, iOS build, release signing, push notifications, deep links.
