// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { docGroups } from '../content/docs/navigation';
import type { DocSlug } from '../content/docs';
import { useTranslation } from '../i18n';
import { SearchTrigger } from './SearchTrigger';
import searchIcon from '../assets/icons/icon-search.svg';

interface Props {
  activeSlug: DocSlug;
  mobile: boolean;
  onSearch: () => void;
}

export function DocsNavigation({ activeSlug, mobile, onSearch }: Props) {
  const { t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  useEffect(() => {
    setMenuOpen(false);
    for (const group of docGroups) {
      const parent = group.items.find(item => item.slug === activeSlug || item.children?.some(child => child.slug === activeSlug));
      if (!parent) continue;
      if (group.collapsible || parent.children) {
        setExpanded(prev => ({ ...prev, [group.labelKey]: true, [parent.slug]: true }));
      }
      break;
    }
  }, [activeSlug]);

  function toggle(id: string, label: string, showLabel = false) {
    return (
      <button className="docs-disclosure" aria-label={label} aria-expanded={!!expanded[id]}
        onClick={() => setExpanded(prev => ({ ...prev, [id]: !prev[id] }))}>
        {showLabel && label}
        <svg aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none">
          <path d="m6 4 4 4-4 4" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </button>
    );
  }

  function link({ slug, labelKey }: { slug: DocSlug; labelKey: string }) {
    return (
      <Link key={slug} to={`/docs/${slug}`} aria-current={slug === activeSlug ? 'page' : undefined}
        onClick={event => {
          if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
          setMenuOpen(false);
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
          <button aria-expanded={menuOpen} onClick={() => setMenuOpen(!menuOpen)}>
            <span aria-hidden="true">☰</span> {t('navbar.docs')}
          </button>
          <button aria-label={t('docs.search.placeholder')} onClick={() => { setMenuOpen(false); onSearch(); }}>
            <img src={searchIcon} alt="" width="18" />
          </button>
        </div>
      ) : (
        <SearchTrigger placeholder={t('docs.search.placeholder')} onClick={onSearch}
          style={{ width: '100%', justifyContent: 'space-between', marginBottom: 20 }} />
      )}
      {(!mobile || menuOpen) && docGroups.map(group => (
        <section key={group.labelKey}>
          <h2>{group.collapsible ? toggle(group.labelKey, t(group.labelKey), true) : t(group.labelKey)}</h2>
          {(!group.collapsible || expanded[group.labelKey]) && group.items.map(item => (
            <React.Fragment key={item.slug}>
              <div className="docs-nav-row">
                {link(item)}
                {item.children && toggle(item.slug, t(item.labelKey))}
              </div>
              {item.children && expanded[item.slug] && <div className="docs-subnav">{item.children.map(link)}</div>}
            </React.Fragment>
          ))}
        </section>
      ))}
    </nav>
  );
}
