import React, { useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ActionIcon,
  Badge,
  Button,
  CloseButton,
  Divider,
  Group,
  Paper,
  Skeleton,
  Stack,
  Text,
  TextInput,
  Title,
  Tooltip,
  UnstyledButton
} from '@mantine/core';
import { IconBuilding, IconInfoCircle, IconPlus, IconSearch, IconTrash, IconUsers } from '@tabler/icons-react';
import { deleteSite, fetchSites } from '../../services/siteService';
import SiteForm from './SiteForm';
import SiteDetailsDrawer from './SiteDetailsDrawer';
import StatusToast from '../Common/StatusToast';
import useApiError from '../../hooks/useApiError';
import { AuthContext } from '../../context/AuthContext';
import { useSite } from '../../context/SiteContext';
import classes from './Site.module.css';

const LOADING_PLACEHOLDER_COUNT = 6;

const matchesSearch = (site, searchTerm) => {
  const wanted = searchTerm.toLowerCase();
  return [site?.name, site?.description].some((value) => (value || '').toLowerCase().includes(wanted));
};

const SiteList = () => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const { isGlobalAdmin, isSiteAdmin } = useContext(AuthContext);
  const { canManageSite } = useSite();
  const [sites, setSites] = useState([]);
  const [isLoading, setIsLoading] = useState(true);
  const [searchTerm, setSearchTerm] = useState('');
  const [isFormOpen, setIsFormOpen] = useState(false);
  const [selectedSite, setSelectedSite] = useState(null);
  const [isDetailDrawerOpen, setIsDetailDrawerOpen] = useState(false);
  const [notification, setNotification] = useState(null);

  const canManage = useCallback(
    (site) => isGlobalAdmin() || canManageSite(site?.id) || isSiteAdmin(site?.name || ''),
    [isGlobalAdmin, canManageSite, isSiteAdmin]
  );

  const visibleSites = useMemo(() => sites.filter((site) => matchesSearch(site, searchTerm)), [sites, searchTerm]);

  const loadSites = useCallback(async () => {
    setIsLoading(true);
    try {
      await withErrorHandling(
        async () => {
          const sitesData = await fetchSites();
          setSites(isGlobalAdmin() ? sitesData : sitesData.filter(canManage));
        },
        { errorMessage: t('sites.unableToLoadSites'), showError: true }
      );
    } finally {
      setIsLoading(false);
    }
  }, [withErrorHandling, t, isGlobalAdmin, canManage]);

  useEffect(() => {
    loadSites();
  }, [loadSites]);

  const showNotification = (message, severity = 'success') => setNotification({ message, severity });

  const describeName = (site) => site?.name || t('sites.unnamedSite');

  const openNewSiteForm = () => {
    setSelectedSite(null);
    setIsFormOpen(true);
  };

  const openSiteDetails = (site) => {
    setSelectedSite(site);
    setIsDetailDrawerOpen(true);
  };

  const handleDeleteSite = async (site) => {
    const name = describeName(site);
    if (!isGlobalAdmin() && !canManageSite(site?.id)) {
      showNotification(t('sites.noPermissionToDelete', { name }), 'error');
      return;
    }
    if (!window.confirm(t('sites.confirmDeleteSite', { name }))) return;

    await withErrorHandling(
      async () => {
        await deleteSite(site.id);
        setSites((previousSites) => previousSites.filter((candidate) => candidate.id !== site.id));
        showNotification(t('sites.siteDeletedSuccess', { name }));
      },
      { errorMessage: t('sites.unableToDeleteSite', { name }), showError: true }
    );
  };

  const handleSaveSite = (site) => {
    setSites((previousSites) => [...previousSites, site]);
    showNotification(t('sites.siteCreatedSuccess', { name: describeName(site) }));
    setIsFormOpen(false);
  };

  const renderSiteCard = (site) => (
    <Paper key={site.id} withBorder p="lg" className={classes.card} onClick={() => openSiteDetails(site)}>
      <Group gap="xs" wrap="nowrap">
        <IconBuilding size={26} color="var(--mantine-primary-color-filled)" />
        <UnstyledButton
          flex={1}
          miw={0}
          onClick={(clickEvent) => {
            clickEvent.stopPropagation();
            openSiteDetails(site);
          }}
        >
          <Title order={3} size="h4" lineClamp={1}>
            {describeName(site)}
          </Title>
        </UnstyledButton>
        {canManage(site) && (
          <Tooltip label={t('common.delete')}>
            <ActionIcon
              variant="subtle"
              color="red"
              aria-label={t('common.delete')}
              onClick={(clickEvent) => {
                clickEvent.stopPropagation();
                handleDeleteSite(site);
              }}
            >
              <IconTrash size={18} />
            </ActionIcon>
          </Tooltip>
        )}
      </Group>

      {site.description && (
        <>
          <Divider />
          <Text size="sm" c="dimmed" lineClamp={3}>
            {site.description}
          </Text>
        </>
      )}

      <Stack gap={6} className={classes.cardFooter}>
        <Badge variant="outline" tt="none" leftSection={<IconUsers size={14} />} w="fit-content">
          {t('sites.members', { count: site.memberCount || 0 })}
        </Badge>
        <Text size="xs" c="dimmed">
          ID: {site.id}
        </Text>
      </Stack>
    </Paper>
  );

  const renderSites = () => {
    if (isLoading) {
      return (
        <div className={classes.cardGrid}>
          {Array.from({ length: LOADING_PLACEHOLDER_COUNT }, (unused, index) => (
            <Skeleton key={index} height={180} />
          ))}
        </div>
      );
    }
    if (visibleSites.length === 0) {
      return (
        <Stack align="center" gap="sm" py={64}>
          <IconInfoCircle size={48} color="var(--mantine-color-dimmed)" />
          <Text c="dimmed" size="lg">
            {t('sites.noSitesFound')}
          </Text>
          <Button variant="default" leftSection={<IconPlus size={16} />} onClick={openNewSiteForm}>
            {t('sites.addSite')}
          </Button>
        </Stack>
      );
    }
    return <div className={classes.cardGrid}>{visibleSites.map(renderSiteCard)}</div>;
  };

  return (
    <div className={classes.list}>
      <Group justify="space-between" mb="lg">
        <Title order={2} size="h3">
          {t('sites.title')}
        </Title>
        <Button leftSection={<IconPlus size={18} />} onClick={openNewSiteForm}>
          {t('sites.addSite')}
        </Button>
      </Group>

      <TextInput
        mb="lg"
        placeholder={t('sites.searchSites')}
        aria-label={t('sites.searchSites')}
        leftSection={<IconSearch size={16} />}
        rightSection={
          searchTerm ? (
            <CloseButton size="sm" aria-label={t('sites.clearSearch')} onClick={() => setSearchTerm('')} />
          ) : null
        }
        value={searchTerm}
        onChange={(changeEvent) => setSearchTerm(changeEvent.currentTarget.value)}
      />

      {renderSites()}

      <SiteForm open={isFormOpen} onClose={() => setIsFormOpen(false)} site={selectedSite} onSave={handleSaveSite} />

      <SiteDetailsDrawer
        open={isDetailDrawerOpen}
        onClose={() => setIsDetailDrawerOpen(false)}
        site={selectedSite}
        onEdit={() => {
          setIsDetailDrawerOpen(false);
          setIsFormOpen(true);
        }}
        onDelete={() => {
          setIsDetailDrawerOpen(false);
          handleDeleteSite(selectedSite);
        }}
        onSiteChanged={loadSites}
      />

      <StatusToast
        message={notification?.message}
        severity={notification?.severity}
        onClose={() => setNotification(null)}
      />
    </div>
  );
};

export default SiteList;
