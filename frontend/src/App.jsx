import React, { useContext } from 'react';
import { BrowserRouter as Router, Navigate, Route, Routes, useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Center, Loader, Stack, Text } from '@mantine/core';
import MainLayout from './components/Layout/MainLayout';
import BookingCalendar from './components/Booking/BookingCalendar';
import AdminPanel from './components/Admin/AdminPanel';
import ProfileManagement from './components/Profile/ProfileManagement';
import Dashboard from './components/Dashboard/Dashboard';
import MyBookingsPage from './components/Booking/MyBookingsPage';
import NotificationsPage from './components/Notifications/NotificationsPage';
import SiteManagement from './components/Admin/SiteManagement';
import IsoManagement from './components/Admin/IsoManagement';
import ResourceExplorer from './components/Resources/ResourceExplorer';
import ErrorNotification from './components/Common/ErrorNotification';
import { AuthContext } from './context/AuthContext';
import { SiteContext } from './context/SiteContext';
import { SiteRoles } from './services/siteService';

const SECTION_PATHS = {
  dashboard: '/',
  resources: '/resources',
  calendar: '/calendar',
  mybookings: '/mybookings',
  admin: '/admin',
  isos: '/isos',
  profile: '/profile',
  notifications: '/notifications',
  sites: '/sites'
};

const ROUTES = [
  { path: SECTION_PATHS.dashboard, section: 'dashboard', Page: Dashboard, requiredRole: SiteRoles.SITE_ADMIN },
  { path: SECTION_PATHS.resources, section: 'resources', Page: ResourceExplorer, requiredRole: SiteRoles.USER },
  { path: SECTION_PATHS.calendar, section: 'calendar', Page: BookingCalendar, requiredRole: SiteRoles.USER },
  { path: SECTION_PATHS.mybookings, section: 'mybookings', Page: MyBookingsPage, requiredRole: SiteRoles.USER },
  { path: SECTION_PATHS.admin, section: 'admin', Page: AdminPanel, requiredRole: SiteRoles.SITE_ADMIN },
  { path: SECTION_PATHS.isos, section: 'isos', Page: IsoManagement, requiredRole: SiteRoles.SITE_ADMIN },
  { path: SECTION_PATHS.profile, section: 'profile', Page: ProfileManagement, requiredRole: SiteRoles.USER },
  { path: SECTION_PATHS.notifications, section: 'notifications', Page: NotificationsPage, requiredRole: SiteRoles.USER },
  { path: SECTION_PATHS.sites, section: 'sites', Page: SiteManagement, requiredRole: null }
];

const LayoutWrapper = ({ element, currentSection, requiredRole }) => {
  const { currentUser, loading, isAuthorized } = useContext(AuthContext);
  const { canManageSites } = useContext(SiteContext);
  const navigate = useNavigate();
  const { t } = useTranslation();

  if (loading) {
    return (
      <Center h="100dvh">
        <Stack align="center" gap="sm">
          <Loader />
          <Text>{t('common.loading')}</Text>
        </Stack>
      </Center>
    );
  }

  if (!currentUser) {
    return <Navigate to="/" replace />;
  }

  const isAllowed = currentSection === 'sites' ? canManageSites() : !requiredRole || isAuthorized(requiredRole);
  if (!isAllowed) {
    return <Navigate to={SECTION_PATHS.calendar} replace />;
  }

  return (
    <MainLayout
      currentSection={currentSection}
      onSectionChange={(section) => navigate(SECTION_PATHS[section] || SECTION_PATHS.dashboard)}
    >
      {element}
    </MainLayout>
  );
};

const App = () => (
  <Router>
    <Routes>
      {ROUTES.map(({ path, section, Page, requiredRole }) => (
        <Route
          key={path}
          path={path}
          element={<LayoutWrapper element={<Page />} currentSection={section} requiredRole={requiredRole} />}
        />
      ))}
      <Route path="/callback" element={<Navigate to={SECTION_PATHS.dashboard} replace />} />
      <Route path="*" element={<Navigate to={SECTION_PATHS.calendar} replace />} />
    </Routes>

    <ErrorNotification />
  </Router>
);

export default App;
