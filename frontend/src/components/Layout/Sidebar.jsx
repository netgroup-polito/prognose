import React, { useContext } from 'react';
import { useTranslation } from 'react-i18next';
import { Divider, Drawer, NavLink, Stack } from '@mantine/core';
import {
  IconBook,
  IconBuilding,
  IconCalendarEvent,
  IconChartBar,
  IconCompass,
  IconExternalLink,
  IconBell,
  IconListDetails,
  IconLogout,
  IconSettings,
  IconUser
} from '@tabler/icons-react';
import { AuthContext } from '../../context/AuthContext';
import { useSite } from '../../context/SiteContext';
import classes from './Layout.module.css';

const DOCUMENTATION_URL = 'https://docs.prognose.crownlabs.polito.it/';
const ICON_SIZE = 20;

const Sidebar = ({ open, onClose, currentSection, onSectionChange }) => {
  const { t } = useTranslation();
  const { logout, isGlobalAdmin, isSiteAdmin } = useContext(AuthContext);
  const { canManageSites } = useSite();
  const isAdministrator = isGlobalAdmin() || isSiteAdmin();

  const mainSections = [
    isAdministrator && { section: 'dashboard', label: t('sidebar.dashboard'), Icon: IconChartBar },
    { section: 'calendar', label: t('sidebar.calendar'), Icon: IconCalendarEvent },
    { section: 'resources', label: t('sidebar.resources'), Icon: IconCompass },
    { section: 'mybookings', label: t('sidebar.myBookings'), Icon: IconListDetails },
    { section: 'profile', label: t('sidebar.myProfile'), Icon: IconUser },
    { section: 'notifications', label: t('sidebar.notifications'), Icon: IconBell }
  ].filter(Boolean);

  const administrationSections = [
    isAdministrator && { section: 'admin', label: t('sidebar.administration'), Icon: IconSettings },
    canManageSites() && { section: 'sites', label: t('sidebar.sites'), Icon: IconBuilding }
  ].filter(Boolean);

  const renderSectionLink = ({ section, label, Icon }) => (
    <NavLink
      key={section}
      component="button"
      label={label}
      leftSection={<Icon size={ICON_SIZE} />}
      active={currentSection === section}
      onClick={() => onSectionChange(section)}
      className={classes.navigationLink}
    />
  );

  return (
    <Drawer opened={open} onClose={onClose} size={260} title={t('appHeader.title')}>
      <Stack gap={2} component="nav">
        {mainSections.map(renderSectionLink)}
        <Divider my="sm" />
        {administrationSections.map(renderSectionLink)}
        <NavLink
          component="a"
          href={DOCUMENTATION_URL}
          target="_blank"
          rel="noopener noreferrer"
          label={t('sidebar.documentation')}
          leftSection={<IconBook size={ICON_SIZE} />}
          rightSection={<IconExternalLink size={14} />}
          className={classes.navigationLink}
        />
        <NavLink
          component="button"
          label={t('sidebar.logout')}
          leftSection={<IconLogout size={ICON_SIZE} />}
          onClick={logout}
          className={classes.navigationLink}
        />
      </Stack>
    </Drawer>
  );
};

export default Sidebar;
