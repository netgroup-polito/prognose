import React, { useCallback, useContext, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ActionIcon,
  Alert,
  Avatar,
  Button,
  Center,
  Drawer,
  Group,
  Loader,
  Tabs,
  Text,
  TextInput,
  Title,
  Tooltip
} from '@mantine/core';
import { IconPencil, IconRefresh, IconSearch, IconShieldPlus, IconTrash, IconUserMinus, IconUserPlus } from '@tabler/icons-react';
import {
  addSiteAdmin,
  addUserToSite,
  fetchSiteAdmins,
  fetchSiteUsers,
  removeSiteAdmin,
  removeUserFromSite
} from '../../services/siteService';
import { AuthContext } from '../../context/AuthContext';
import { useSite } from '../../context/SiteContext';
import useApiError from '../../hooks/useApiError';
import UserSelectionDialog from './UserSelectionDialog';
import StatusToast from '../Common/StatusToast';
import { describeUserInitials, describeUserName, matchesUserSearch } from '../../utils/userDisplay';
import classes from './Site.module.css';

const DRAWER_WIDTH_IN_PIXELS = 500;

const DRAWER_TABS = {
  MEMBERS: 'members',
  ADMINISTRATORS: 'administrators'
};

const SiteDetailsDrawer = ({ open, onClose, site, onEdit, onDelete, onSiteChanged }) => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const { currentUser, isGlobalAdmin } = useContext(AuthContext);
  const { canManageSite } = useSite();
  const [activeTab, setActiveTab] = useState(DRAWER_TABS.MEMBERS);
  const [members, setMembers] = useState([]);
  const [admins, setAdmins] = useState([]);
  const [isLoadingMembers, setIsLoadingMembers] = useState(false);
  const [isLoadingAdmins, setIsLoadingAdmins] = useState(false);
  const [searchTerm, setSearchTerm] = useState('');
  const [openSelection, setOpenSelection] = useState(null);
  const [notification, setNotification] = useState(null);

  const canEdit = Boolean(site) && (isGlobalAdmin() || canManageSite(site.id));

  const loadSiteData = useCallback(async () => {
    if (!site) return;
    setIsLoadingMembers(true);
    setIsLoadingAdmins(true);
    const loadMembers = withErrorHandling(
      async () => setMembers(await fetchSiteUsers(site.id)),
      { errorMessage: t('sites.unableToLoadMembers'), showError: true }
    ).finally(() => setIsLoadingMembers(false));
    const loadAdmins = withErrorHandling(
      async () => setAdmins(await fetchSiteAdmins(site.id)),
      { errorMessage: t('sites.unableToLoadAdmins'), showError: true }
    ).finally(() => setIsLoadingAdmins(false));
    await Promise.all([loadMembers, loadAdmins]);
  }, [site, withErrorHandling, t]);

  useEffect(() => {
    if (site && open) loadSiteData();
  }, [site, open, loadSiteData]);

  const showNotification = (message, severity = 'success') => setNotification({ message, severity });

  const notifySiteChanged = () => {
    if (onSiteChanged) onSiteChanged();
  };

  const addMember = (user) =>
    withErrorHandling(
      async () => {
        await addUserToSite(site.id, user.id);
        notifySiteChanged();
      },
      { errorMessage: t('sites.unableToAddUser', { name: describeUserName(user) }), showError: true }
    );

  const addAdministrator = (user) =>
    withErrorHandling(
      async () => {
        await addSiteAdmin(site.id, user.id);
        notifySiteChanged();
      },
      { errorMessage: t('sites.unableToAddAdmin', { name: describeUserName(user) }), showError: true }
    );

  const removeMember = async (user) => {
    const name = user.username || describeUserName(user);
    if (!window.confirm(t('sites.confirmRemoveUser', { name, site: site.name }))) return;
    await withErrorHandling(
      async () => {
        await removeUserFromSite(site.id, user.id);
        setMembers((previous) => previous.filter((member) => member.id !== user.id));
        notifySiteChanged();
        showNotification(t('sites.userRemovedSuccess', { name, site: site.name }));
      },
      { errorMessage: t('sites.unableToRemoveUser', { name }), showError: true }
    );
  };

  const removeAdministrator = async (user) => {
    const name = user.username || describeUserName(user);
    if (!window.confirm(t('sites.confirmRemoveAdmin', { name, site: site.name }))) return;
    await withErrorHandling(
      async () => {
        await removeSiteAdmin(site.id, user.id);
        setAdmins((previous) => previous.filter((admin) => admin.id !== user.id));
        notifySiteChanged();
        showNotification(t('sites.adminRemovedSuccess', { name, site: site.name }));
      },
      { errorMessage: t('sites.unableToRemoveAdmin', { name }), showError: true }
    );
  };

  const closeSelection = () => {
    setOpenSelection(null);
    loadSiteData();
  };

  const renderUsers = ({ users, isLoading, emptyKey, noMatchKey, removeLabelKey, onRemove, avatarColor }) => {
    if (isLoading) {
      return (
        <Center py="xl">
          <Loader />
        </Center>
      );
    }
    const visibleUsers = users.filter((user) => matchesUserSearch(user, searchTerm));
    if (visibleUsers.length === 0) {
      return (
        <Text c="dimmed" ta="center" py="xl">
          {searchTerm ? t(noMatchKey) : t(emptyKey)}
        </Text>
      );
    }
    return (
      <div>
        {visibleUsers.map((user) => (
          <div key={user.id} className={classes.userRow}>
            <Avatar radius="xl" color={avatarColor(user)} variant="filled">
              {describeUserInitials(user)}
            </Avatar>
            <div className={classes.userRowText}>
              <Text size="sm" fw={500} truncate="end">
                {describeUserName(user)}
              </Text>
              <Text size="xs" c="dimmed" truncate="end">
                {user.email}
              </Text>
            </div>
            {currentUser.id !== user.id && canEdit && (
              <Tooltip label={t(removeLabelKey)}>
                <ActionIcon variant="subtle" color="gray" aria-label={t(removeLabelKey)} onClick={() => onRemove(user)}>
                  <IconUserMinus size={18} />
                </ActionIcon>
              </Tooltip>
            )}
          </div>
        ))}
      </div>
    );
  };

  const countBadge = (count) => (
    <Text span size="sm" c="dimmed">
      {count}
    </Text>
  );

  return (
    <Drawer
      opened={open && Boolean(site)}
      onClose={onClose}
      position="right"
      size={DRAWER_WIDTH_IN_PIXELS}
      closeButtonProps={{ 'aria-label': t('common.close') }}
      title={
        site && (
          <Group gap="xs">
            <Title order={2} size="h4">
              {site.name}
            </Title>
            {canEdit && (
              <>
                <Tooltip label={t('common.edit')}>
                  <ActionIcon variant="subtle" color="gray" aria-label={t('common.edit')} onClick={onEdit}>
                    <IconPencil size={18} />
                  </ActionIcon>
                </Tooltip>
                <Tooltip label={t('common.delete')}>
                  <ActionIcon variant="subtle" color="red" aria-label={t('common.delete')} onClick={() => onDelete(site)}>
                    <IconTrash size={18} />
                  </ActionIcon>
                </Tooltip>
              </>
            )}
          </Group>
        )
      }
    >
      {site && (
        <>
          {site.description && (
            <Text size="sm" c="dimmed" mb="md">
              {site.description}
            </Text>
          )}

          <Tabs value={activeTab} onChange={(tab) => tab && setActiveTab(tab)}>
            <Tabs.List mb="md">
              <Tabs.Tab value={DRAWER_TABS.MEMBERS} rightSection={countBadge(members.length)}>
                {t('sites.membersHeader')}
              </Tabs.Tab>
              <Tabs.Tab value={DRAWER_TABS.ADMINISTRATORS} rightSection={countBadge(admins.length)}>
                {t('sites.admins')}
              </Tabs.Tab>
            </Tabs.List>

            <Group gap="xs" mb="md" wrap="nowrap">
              <TextInput
                flex={1}
                data-autofocus
                placeholder={t('sites.searchUsers')}
                aria-label={t('sites.searchUsers')}
                leftSection={<IconSearch size={16} />}
                value={searchTerm}
                onChange={(changeEvent) => setSearchTerm(changeEvent.currentTarget.value)}
              />
              <Tooltip label={t('sites.refresh')}>
                <ActionIcon
                  variant="default"
                  size="input-md"
                  aria-label={t('sites.refresh')}
                  loading={isLoadingMembers || isLoadingAdmins}
                  onClick={loadSiteData}
                >
                  <IconRefresh size={18} />
                </ActionIcon>
              </Tooltip>
              {canEdit && activeTab === DRAWER_TABS.MEMBERS && (
                <Button
                  variant="default"
                  leftSection={<IconUserPlus size={16} />}
                  onClick={() => setOpenSelection(DRAWER_TABS.MEMBERS)}
                >
                  {t('sites.addUser')}
                </Button>
              )}
              {canEdit && activeTab === DRAWER_TABS.ADMINISTRATORS && (
                <Button
                  variant="default"
                  leftSection={<IconShieldPlus size={16} />}
                  onClick={() => setOpenSelection(DRAWER_TABS.ADMINISTRATORS)}
                >
                  {t('sites.addAdmin')}
                </Button>
              )}
            </Group>

            {!canEdit && (
              <Alert color="blue" variant="light" mb="md">
                {t('sites.viewOnlyMode')}
              </Alert>
            )}

            <Tabs.Panel value={DRAWER_TABS.MEMBERS}>
              {renderUsers({
                users: members,
                isLoading: isLoadingMembers,
                emptyKey: 'sites.noMembersInSite',
                noMatchKey: 'sites.noUsersMatchingSearch',
                removeLabelKey: 'sites.removeFromSite',
                onRemove: removeMember,
                avatarColor: (user) => (user.role === 'ADMIN' ? 'grape' : 'rack')
              })}
            </Tabs.Panel>
            <Tabs.Panel value={DRAWER_TABS.ADMINISTRATORS}>
              {renderUsers({
                users: admins,
                isLoading: isLoadingAdmins,
                emptyKey: 'sites.noAdminsInSite',
                noMatchKey: 'sites.noAdminsMatchingSearch',
                removeLabelKey: 'sites.removeAdminRole',
                onRemove: removeAdministrator,
                avatarColor: () => 'grape'
              })}
            </Tabs.Panel>
          </Tabs>

          <UserSelectionDialog
            open={openSelection === DRAWER_TABS.MEMBERS}
            onClose={closeSelection}
            onSelect={addMember}
            excludeUserIds={members.map((member) => member.id)}
          />
          <UserSelectionDialog
            open={openSelection === DRAWER_TABS.ADMINISTRATORS}
            onClose={closeSelection}
            onSelect={addAdministrator}
            excludeUserIds={admins.map((admin) => admin.id)}
            isAdminSelection
          />
        </>
      )}

      <StatusToast
        message={notification?.message}
        severity={notification?.severity}
        onClose={() => setNotification(null)}
      />
    </Drawer>
  );
};

export default SiteDetailsDrawer;
