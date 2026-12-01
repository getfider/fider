/* eslint-disable @typescript-eslint/no-var-requires */
import React from "react"
import { renderToStaticMarkup } from "react-dom/server"
import { Fider, FiderContext } from "./services/fider"
import { AppShell, DevBanner, ReadOnlyNotice, FreePlanLimitNotice } from "./components"

import { activateI18NSync } from "./services"
import { I18nProvider } from "@lingui/react"

// NOTE: All locale definitions are centralized in app/models/enum/locale.go
// See locale/locales.ts for the complete list of steps when adding a new locale
// Locale files must be bundled for SSR to work synchronously
const messages: { [key: string]: any } = {
  en: require(`../locale/en/client`),
  "pt-BR": require(`../locale/pt-BR/client`),
  "sv-SE": require(`../locale/sv-SE/client`),
  it: require(`../locale/it/client`),
  "es-ES": require(`../locale/es-ES/client`),
  "zh-CN": require(`../locale/zh-CN/client`),
  "zh-TW": require(`../locale/zh-TW/client`),
  el: require(`../locale/el/client`),
  nl: require(`../locale/nl/client`),
  de: require(`../locale/de/client`),
  fr: require(`../locale/fr/client`),
  ja: require(`../locale/ja/client`),
  pl: require(`../locale/pl/client`),
  ru: require(`../locale/ru/client`),
  sk: require(`../locale/sk/client`),
  tr: require(`../locale/tr/client`),
  ar: require(`../locale/ar/client`),
  fa: require(`../locale/fa/client`),
  cs: require(`../locale/cs/client`),
  ko: require(`../locale/ko/client`),
}

// ESBuild doesn't support Dynamic Imports, so we need to map them statically
// But at least only public routes will be here, as routes behind authentication won't be crawled anyway
const pages: { [key: string]: any } = {
  "Home/Home.page": require(`./pages/Home/Home.page`),
  "ShowPost/ShowPost.page": require(`./pages/ShowPost/ShowPost.page`),
  "SignIn/SignIn.page": require(`./pages/SignIn/SignIn.page`),
  "SignUp/SignUp.page": require(`./pages/SignUp/SignUp.page`),
  "SignUp/PendingActivation.page": require(`./pages/SignUp/PendingActivation.page`),
  "Legal/Legal.page": require(`./pages/Legal/Legal.page`),
  "DesignSystem/DesignSystem.page": require(`./pages/DesignSystem/DesignSystem.page`),
  "Error/Maintenance.page": require(`./pages/Error/Maintenance.page`),
  "Error/Error401.page": require(`./pages/Error/Error401.page`),
  "Error/Error403.page": require(`./pages/Error/Error403.page`),
  "Error/Error404.page": require(`./pages/Error/Error404.page`),
  "Error/Error410.page": require(`./pages/Error/Error410.page`),
  "Error/Error500.page": require(`./pages/Error/Error500.page`),
  "Error/NotInvited.page": require(`./pages/Error/NotInvited.page`),
  "Error/AccessDenied.page": require(`./pages/Error/AccessDenied.page`),
}

function ssrRender(url: string, args: any) {
  const fider = Fider.initialize({ ...args })
  // Fall back to English rather than crashing SSR when a locale is registered elsewhere but missing from the map above
  const i18n = activateI18NSync(fider.currentLocale, (messages[fider.currentLocale] ?? messages.en).messages)
  const component = pages[fider.session.page]?.default
  if (!component) {
    throw new Error(`Page not found: ${fider.session.page}`)
  }

  window.location.href = url

  return renderToStaticMarkup(
    <I18nProvider i18n={i18n}>
      <FiderContext.Provider value={fider}>
        <DevBanner />
        <ReadOnlyNotice />
        <FreePlanLimitNotice />
        <AppShell page={fider.session.page}>{React.createElement(component, args.props)}</AppShell>
      </FiderContext.Provider>
    </I18nProvider>
  )
}

;(globalThis as any).ssrRender = ssrRender
