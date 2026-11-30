import { h, render, Fragment } from 'preact';
import { useState, useEffect, useMemo, useRef, useCallback } from 'preact/hooks';
import { CollapsibleValue, PrettyJSON } from './components/Details';
import { PropertyTable } from './components/PropertyTable';
import { Tabs } from './components/Tabs';

export const preact = { h, render, Fragment };
export const hooks = { useState, useEffect, useMemo, useRef, useCallback };
export const ui = { CollapsibleValue, PrettyJSON, PropertyTable, Tabs };

export type TagFactory = (...args: any[]) => any;
export type TagsKit = Record<string, TagFactory>;

function isPropsObject(val: any): boolean {
  if (typeof val !== 'object' || val === null || Array.isArray(val)) {
    return false;
  }
  // Preact VNodes carry `__v` (or `type` + `props` + `constructor === undefined`)
  if ('__v' in val || (val.constructor === undefined && 'type' in val && 'props' in val)) {
    return false;
  }
  return true;
}

const tagCache = new Map<string, TagFactory>();

export const tags: TagsKit = new Proxy({} as TagsKit, {
  get(_target, prop: string | symbol) {
    if (typeof prop !== 'string') {
      return undefined;
    }
    let fn = tagCache.get(prop);
    if (!fn) {
      fn = (...args: any[]) => {
        if (args.length > 0 && isPropsObject(args[0])) {
          return h(prop as any, args[0], ...args.slice(1));
        }
        return h(prop as any, null, ...args);
      };
      tagCache.set(prop, fn);
    }
    return fn;
  },
});

export type PreactKit = typeof preact;
export type HooksKit = typeof hooks;
export type UIKit = typeof ui;

export interface MiniPluginContext {
  id: string;
  title: string;
  data: any;
  payload: any;
  selectedId: string | null;
  setSelectedId: (id: string | null) => void;
  searchQuery?: string;
  expandAllVersion?: number;
  collapseAllVersion?: number;
  dispatch: (action: string, params?: any) => Promise<any>;
  jumpToDOM: (domUniqueId: string) => void;
  preact: PreactKit;
  tags: TagsKit;
  hooks: HooksKit;
  ui: UIKit;
}

export interface MiniPluginDefinition {
  id: string;
  Sidebar?: (ctx: MiniPluginContext) => any;
  Details?: (ctx: MiniPluginContext) => any;
  render?: (container: HTMLElement, ctx: MiniPluginContext) => void | (() => void);
  renderSidebar?: (container: HTMLElement, ctx: MiniPluginContext) => void | (() => void);
  renderDetails?: (container: HTMLElement, ctx: MiniPluginContext) => void | (() => void);
}

export interface KiteDevToolsHost {
  registerPlugin: (def: MiniPluginDefinition) => void;
  getPlugin: (id: string) => MiniPluginDefinition | undefined;
  dispatch: (extId: string, action: string, params?: any) => Promise<any>;
  preact: PreactKit;
  tags: TagsKit;
  hooks: HooksKit;
  ui: UIKit;
}

declare global {
  interface Window {
    KiteDevTools?: KiteDevToolsHost;
  }
}

const pluginRegistry = new Map<string, MiniPluginDefinition>();
const loadedScripts = new Map<string, Promise<void>>();
const listeners = new Set<() => void>();

function notifyListeners() {
  for (const listener of listeners) {
    listener();
  }
}

export function subscribePlugins(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function getPlugin(id: string): MiniPluginDefinition | undefined {
  return pluginRegistry.get(id);
}

export async function dispatchExtensionAction(extId: string, action: string, params?: any): Promise<any> {
  const res = await fetch(`/extensions/${encodeURIComponent(extId)}/action`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ action, params }),
  });

  let body: any = null;
  try {
    body = await res.json();
  } catch {
    // ignore JSON parse failure if server returned non-JSON error body
  }

  if (!res.ok) {
    const errMsg = (body && body.error) || `Action "${action}" failed with status ${res.status}`;
    throw new Error(errMsg);
  }

  return body;
}

export function ensurePluginScriptLoaded(extId: string): Promise<void> {
  const existing = loadedScripts.get(extId);
  if (existing) {
    return existing;
  }

  const promise = new Promise<void>((resolve, reject) => {
    const script = document.createElement('script');
    script.type = 'module';
    script.src = `/extensions/${encodeURIComponent(extId)}/plugin.js`;
    script.onload = () => resolve();
    script.onerror = () => {
      loadedScripts.delete(extId);
      reject(new Error(`Failed to load plugin script for extension "${extId}"`));
    };
    document.head.appendChild(script);
  });

  loadedScripts.set(extId, promise);
  return promise;
}

function registerPlugin(def: MiniPluginDefinition) {
  if (!def || !def.id) {
    throw new Error('KiteDevTools.registerPlugin requires a definition with an "id"');
  }
  pluginRegistry.set(def.id, def);
  notifyListeners();
}

if (typeof window !== 'undefined') {
  window.KiteDevTools = {
    registerPlugin,
    getPlugin,
    dispatch: dispatchExtensionAction,
    preact,
    tags,
    hooks,
    ui,
  };
}
