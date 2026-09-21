import React, { useContext } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { ActionIcon, Avatar, Burger, Menu, Title, Tooltip } from '@mantine/core';
import { IconBuilding, IconLogout, IconShieldLock, IconUser, IconUserCircle, IconUserShield } from '@tabler/icons-react';
import { AuthContext } from '../../context/AuthContext';
import { useSite } from '../../context/SiteContext';
import NotificationMenu from '../Notifications/NotificationMenu';
import LanguageSelector from '../LanguageSelector/LanguageSelector';
import ThemeSwitcher from '../ThemeSwitcher/ThemeSwitcher';
import SiteSelector from '../Site/SiteSelector';
import classes from './Layout.module.css';

const ROLE_COLORS = {
  globalAdministrator: 'yellow',
  siteAdministrator: 'red',
  user: undefined
};

const AppHeader = ({ isNavigationOpen, onMenuClick }) => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { currentUser, logout, isGlobalAdmin, isSiteAdmin } = useContext(AuthContext);
  const { canManageSites } = useSite();

  const role = isGlobalAdmin() ? 'globalAdministrator' : isSiteAdmin() ? 'siteAdministrator' : 'user';
  const roleLabels = {
    globalAdministrator: t('appHeader.roleGlobalAdministrator'),
    siteAdministrator: t('appHeader.roleSiteAdministrator'),
    user: t('appHeader.roleUser')
  };
  const AdministrationIcon = role === 'globalAdministrator' ? IconShieldLock : IconUserShield;
  const administrationIconColor = `var(--mantine-color-${ROLE_COLORS[role] || 'gray'}-filled)`;

  return (
    <div className={classes.header}>
      <Burger
        opened={isNavigationOpen}
        onClick={onMenuClick}
        size="sm"
        aria-label={t('appHeader.openNavigation')}
      />
      <Title order={1} size="h4" className={classes.title}>
        {t('appHeader.title')}
      </Title>

      <div className={classes.headerActions}>
        <SiteSelector />
        <LanguageSelector />
        <ThemeSwitcher />
        <NotificationMenu />

        <Menu position="bottom-end" width={220}>
          <Tooltip label={roleLabels[role]}>
            <Menu.Target>
              <ActionIcon variant="subtle" color="gray" size="lg" radius="xl" aria-label={t('appHeader.accountMenu')}>
                {currentUser?.avatar ? (
                  <Avatar size={32} color={ROLE_COLORS[role]} variant="filled">
                    {currentUser.avatar}
                  </Avatar>
                ) : (
                  <IconUserCircle size={24} />
                )}
              </ActionIcon>
            </Menu.Target>
          </Tooltip>

          <Menu.Dropdown>
            <Menu.Label>{roleLabels[role]}</Menu.Label>
            <Menu.Item leftSection={<IconUser size={16} />} onClick={() => navigate('/profile')}>
              {t('appHeader.profile')}
            </Menu.Item>
            {role !== 'user' && (
              <Menu.Item
                leftSection={<AdministrationIcon size={16} color={administrationIconColor} />}
                onClick={() => navigate('/admin')}
              >
                {t('appHeader.administration')}
              </Menu.Item>
            )}
            {canManageSites() && (
              <Menu.Item
                leftSection={<IconBuilding size={16} color={administrationIconColor} />}
                onClick={() => navigate('/sites')}
              >
                {t('appHeader.siteManagement')}
              </Menu.Item>
            )}
            <Menu.Divider />
            <Menu.Item leftSection={<IconLogout size={16} />} onClick={logout}>
              {t('appHeader.logout')}
            </Menu.Item>
          </Menu.Dropdown>
        </Menu>
      </div>
    </div>
  );
};

export default AppHeader;
