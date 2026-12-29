// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import React, { useEffect, useRef, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { docGroups, type Page } from '../content/docs/navigation';
import type { DocSlug } from '../content/docs';
import { useTranslation } from '../i18n';
import { SearchTrigger } from './SearchTrigger';
import searchIcon from '../assets/icons/icon-search.svg';

interface Props {
  activeSlug: DocSlug;
  mobile: boolean;
  searchOpen: boolean;
  searchButtonRef: React.Ref<HTMLButtonElement>;
  onSearch: (trigger: HTMLButtonElement) => void;
  onMobileSelect: (slug: DocSlug) => void;
}

export function DocsNavigation({ activeSlug, mobile, searchOpen, searchButtonRef, onSearch, onMobileSelect }: Props) {
  const { t } = useTranslation();
  const { key } = useLocation();
  const menuButton = useRef<HTMLButtonElement>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [overrides, setOverrides] = useState<Record<string, boolean>>({});

  useEffect(() => {
    setMenuOpen(false);
  }, [key, mobile]);

  useEffect(() => {
    // Manual expansions persist, but a collapsed active branch must reopen on the next deep link.
    setOverrides(prev => {
      if (!Object.values(prev).includes(false)) return prev;
      return Object.fromEntries(Object.entries(prev).filter(([, open]) => open));
    });
  }, [activeSlug]);

  useEffect(() => {
    if (!menuOpen || searchOpen) return;
    const dismiss = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      setMenuOpen(false);
      menuButton.current?.focus();
    };
    window.addEventListener('keydown', dismiss);
    return () => window.removeEventListener('keydown', dismiss);
  }, [menuOpen, searchOpen]);

  function renderToggle(id: string, label: string, open: boolean, showLabel = false) {
    return (
      <button className="docs-disclosure" aria-label={label} aria-expanded={open} aria-controls={`docs-${id}`}
        onClick={() => setOverrides(prev => ({ ...prev, [id]: !open }))}>
        {showLabel && label}
        <svg aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none">
          <path d="m6 4 4 4-4 4" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </button>
    );
  }

  function renderLink({ slug, labelKey }: Page) {
    return (
      <Link key={slug} to={`/docs/${slug}`} aria-current={slug === activeSlug ? 'page' : undefined}
        onClick={event => {
          if (event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
          if (mobile) {
            setMenuOpen(false);
            onMobileSelect(slug);
          }
          window.scrollTo(0, 0);
        }}>
        {t(labelKey)}
      </Link>
    );
  }

  return (
    <nav className="docs-navigation" aria-label={t('navbar.docs')}>
      {mobile ? (
        <div className="docs-mobile-bar">
          <button ref={menuButton} aria-expanded={menuOpen} aria-controls="docs-menu" onClick={() => setMenuOpen(!menuOpen)}>
            <span aria-hidden="true">☰</span> {t('navbar.docs')}
          </button>
          <button ref={searchButtonRef} aria-label={t('docs.search.placeholder')} onClick={event => {
            setMenuOpen(false);
            onSearch(event.currentTarget);
          }}>
            <img src={searchIcon} alt="" width="18" />
          </button>
        </div>
      ) : (
        <SearchTrigger buttonRef={searchButtonRef} placeholder={t('docs.search.placeholder')} onClick={event => onSearch(event.currentTarget)}
          style={{ width: '100%', justifyContent: 'space-between', marginBottom: 20 }} />
      )}
      <div id="docs-menu" hidden={mobile && !menuOpen}>
        {docGroups.map(group => {
          const activeItem = group.items.find(item =>
            item.slug === activeSlug || item.children?.some(child => child.slug === activeSlug),
          );
          const expanded = !group.collapsible || (overrides[group.labelKey] ?? !!activeItem);
          const label = t(group.labelKey);
          return (
            <section key={group.labelKey}>
              <h2 className={group.collapsible ? undefined : 'docs-group-label'}>
                {group.collapsible ? renderToggle(group.labelKey, label, expanded, true) : label}
              </h2>
              <div id={`docs-${group.labelKey}`} hidden={!expanded}>
                {group.items.map(item => {
                  const open = overrides[item.slug] ?? (item === activeItem);
                  return (
                    <React.Fragment key={item.slug}>
                      <div className="docs-nav-row">
                        {renderLink(item)}
                        {item.children && renderToggle(item.slug, t(item.labelKey), open)}
                      </div>
                      {item.children && (
                        <div id={`docs-${item.slug}`} className="docs-subnav" hidden={!open}>
                          {item.children.map(renderLink)}
                        </div>
                      )}
                    </React.Fragment>
                  );
                })}
              </div>
            </section>
          );
        })}
      </div>
    </nav>
  );
}
