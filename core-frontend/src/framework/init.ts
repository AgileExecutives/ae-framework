// =============================================================================
// BASE-APP MINIMAL WORKING EXPORTS
// =============================================================================
// Only exports that work without dependency issues

import { createApp } from 'vue'
import { createI18n } from 'vue-i18n'
import type { LocaleMessage } from '@intlify/core-base'
import type { RouteRecordRaw } from 'vue-router'

// Import language files
import en from './locales/en.ts'
import de from './locales/de.ts'
import routerInstance from './router/index.ts'
import { createPinia } from 'pinia'

// Export router for app-level access
export const router = routerInstance

// Create base routes function (re-exported for compatibility)
export { createBaseRoutes } from './router/shared-routes.ts'
import { addCatchAllRoute } from './router/shared-routes.ts'

// auth route protection middleware
export { addMiddleware } from './router/middleware.ts'
import { addMiddleware } from './router/middleware.ts'

// Auth store
export * from './stores/auth-types.ts'
export { useAuthStore } from './stores/auth.ts'

export interface CreateBaseAppOptions {
    routes?: RouteRecordRaw[]
    overrideRoot?: boolean  // If true, removes the default '/' route
    locales?: Record<string, LocaleMessage>
}

export function createBaseApp(AppComponent: any, options?: CreateBaseAppOptions) {

    const baseMessages: Record<string, LocaleMessage> = {
        en,
        de,
    }
    const messages = mergeLocaleMessages(baseMessages, options?.locales)
    const i18n = createI18n({
        legacy: false,
        locale: 'de',
        messages,
    })
    
    const app = createApp(AppComponent)
    const pinia = createPinia()
    app.use(pinia)
    
    // Remove the default root route if overrideRoot is true
    if (options?.overrideRoot) {
        routerInstance.removeRoute('AuthRestrictedView')
    }
    
    // Add additional routes if provided
    if (options?.routes) {
        options.routes.forEach(route => {
            routerInstance.addRoute(route)
        })
    }
    
    // Add catch-all route
    addCatchAllRoute(routerInstance)

    app.use(routerInstance)
    app.use(i18n)
    
    // Add middleware AFTER Pinia is registered
    addMiddleware(routerInstance)

    return { app, router: routerInstance }
}

function mergeLocaleMessages(
    baseMessages: Record<string, LocaleMessage>,
    appMessages?: Record<string, LocaleMessage>,
) {
    if (!appMessages) {
        return baseMessages
    }

    const merged: Record<string, LocaleMessage> = {}
    const localeNames = new Set([...Object.keys(baseMessages), ...Object.keys(appMessages)])

    localeNames.forEach((localeName) => {
        merged[localeName] = deepMerge(
            baseMessages[localeName] ?? {},
            appMessages[localeName] ?? {},
        )
    })

    return merged
}

function deepMerge(
    base: LocaleMessage,
    extension: LocaleMessage,
): LocaleMessage {
    const merged: LocaleMessage = { ...base }

    Object.entries(extension).forEach(([key, value]) => {
        const baseValue = merged[key]
        if (
            baseValue &&
            value &&
            typeof baseValue === 'object' &&
            typeof value === 'object' &&
            !Array.isArray(baseValue) &&
            !Array.isArray(value)
        ) {
            merged[key] = deepMerge(
                baseValue as LocaleMessage,
                value as LocaleMessage,
            )
        } else {
            merged[key] = value
        }
    })

    return merged
}

// App Configuration
export { useAppConfig } from './composables/useAppConfig.ts'
export { useDarkMode } from './composables/useDarkMode.ts'
export { useToast } from './composables/useToast.ts'

// Core Components
export * from './components/index.ts'

// Additional component exports for direct access
export { default as SingleFormCard } from './components/SingleFormCard.vue'
export { default as AuthLayout } from './components/AuthLayout.vue'
export { default as ThemeToggle } from './components/ThemeToggle.vue'
export { default as LocaleSwitcher } from './components/LocaleSwitcher.vue'
export { default as LegalLinks } from './components/LegalLinks.vue'

