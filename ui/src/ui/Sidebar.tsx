/**
 * The shell's layout: the shared rail, or the phone menu below `lg`, beside
 * the page. What they look like and do lives in ui-shared (`AppRail`,
 * `MobileNav`), the same in every product; NIAC passes its pages, its mark and
 * its texts.
 */

import type {
  AppNavGroup,
  AppNavLinkProps,
  AppNavProps,
} from '@mustardseednetworks/ui-shared/AppNav';
import { AppRail } from '@mustardseednetworks/ui-shared/AppRail';
import { MobileNav } from '@mustardseednetworks/ui-shared/MobileNav';
import { SkipLink } from '@mustardseednetworks/ui-shared/SkipLink';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation } from 'react-router';
import msnLogo from '../assets/msn-logo.svg';
import { safeStorage } from '../utils/storage';
import { ProductMark } from './ProductMark';

/** What the rail footer needs from the app; the layout adds the company mark. */
export type SidebarFooterProps = Omit<AppNavProps['footer'], 'mark'>;

interface SidebarLayoutProps {
  groups: readonly AppNavGroup[];
  footer: SidebarFooterProps;
  children: ReactNode;
}

const renderNavLink = ({ href, ...props }: AppNavLinkProps) => <Link to={href} {...props} />;

export function SidebarLayout({ groups, footer, children }: SidebarLayoutProps) {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const nav: AppNavProps = {
    groups,
    currentPath: pathname,
    renderLink: renderNavLink,
    brand: { mark: <ProductMark />, name: t('app.title') },
    footer: {
      ...footer,
      mark: {
        src: msnLogo,
        /* allow-hardcoded: a company name is a proper noun, not copy. */
        name: 'Mustard Seed Networks',
      },
    },
    labels: {
      navigation: t('accessibility.navigationRail'),
      menu: t('accessibility.navigationMenu'),
      openMenu: t('accessibility.openMenu'),
      closeMenu: t('accessibility.closeMenu'),
      collapse: t('accessibility.collapseSidebar'),
      expand: t('accessibility.expandSidebar'),
    },
  };

  return (
    <div className="min-h-screen text-text-primary bg-gradient-to-br from-surface-base via-surface-raised to-surface-deep lg:flex">
      <SkipLink label={t('accessibility.skipToMainContent')} />
      <MobileNav {...nav} />
      <AppRail {...nav} storage={safeStorage} />
      <main id="main-content" tabIndex={-1} className="min-w-0 flex-1 focus:outline-none">
        <div className="pad">{children}</div>
      </main>
    </div>
  );
}
