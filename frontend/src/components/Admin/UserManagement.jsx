import React, { useContext, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ActionIcon,
  Avatar,
  Button,
  Center,
  Group,
  Loader,
  Paper,
  Select,
  Switch,
  Table,
  Text,
  TextInput,
  Title,
  Tooltip
} from '@mantine/core';
import {
  IconDisc,
  IconFilter,
  IconPencil,
  IconPlus,
  IconSearch,
  IconShieldLock,
  IconTrash,
  IconUser,
  IconUserShield
} from '@tabler/icons-react';
import UserForm from '../Users/UserForm';
import StatusPill from '../Common/StatusPill';
import StatusToast from '../Common/StatusToast';
import {
  assignCustomIsoRole,
  createUser,
  deleteUser,
  fetchUsers,
  removeCustomIsoRole,
  updateUser
} from '../../services/userService';
import useApiError from '../../hooks/useApiError';
import { SiteRoles } from '../../services/siteService';
import { AuthContext } from '../../context/AuthContext';
import { useSite } from '../../context/SiteContext';
import classes from './Admin.module.css';

const CUSTOM_IMAGE_ROLE = 'custom-iso-uploader';
const CUSTOM_IMAGE_ROLE_AS_SENT_BY_BACKEND = 'CUSTOM-ISO-UPLOADER';
const ALL_ROLES = '';

const normalizeRole = (role) => role.replace(/^ROLE_/, '').toLowerCase().replace(/_/g, '-');

const hasCustomImageRole = (user) => Boolean(user?.roles?.some((role) => role.toLowerCase() === CUSTOM_IMAGE_ROLE));

const SITE_ADMIN_ROLE_SUFFIX = '_site_admin';

const isGlobalAdminRole = (role) => role.toLowerCase() === 'global_admin';

const isSiteAdminRole = (role) => role.toLowerCase().endsWith(SITE_ADMIN_ROLE_SUFFIX);

const isPlainUserRole = (role) => role.toLowerCase() === 'user';

const isShownRole = (role) => isGlobalAdminRole(role) || isSiteAdminRole(role) || isPlainUserRole(role);

const describeRoleColor = (role) => {
  if (isGlobalAdminRole(role)) return 'yellow';
  if (isSiteAdminRole(role)) return 'red';
  return 'gray';
};

const matchesSearch = (user, searchTerm) => {
  const wanted = searchTerm.toLowerCase();
  return [user.username, user.firstName, user.lastName, user.email].some(
    (value) => value && value.toLowerCase().includes(wanted)
  );
};

const describeInitial = (user) =>
  user.firstName ? user.firstName.charAt(0) : user.username ? user.username.charAt(0).toUpperCase() : 'U';

const UserManagement = () => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const { isGlobalAdmin } = useContext(AuthContext);
  const { currentSite } = useSite();
  const [users, setUsers] = useState([]);
  const [isLoading, setIsLoading] = useState(true);
  const [isUserModalOpen, setIsUserModalOpen] = useState(false);
  const [selectedUser, setSelectedUser] = useState(null);
  const [searchTerm, setSearchTerm] = useState('');
  const [roleFilter, setRoleFilter] = useState(ALL_ROLES);
  const [notification, setNotification] = useState(null);

  const showNotification = (message, severity = 'success') => setNotification({ message, severity });

  useEffect(() => {
    const loadUsers = async () => {
      setIsLoading(true);
      try {
        await withErrorHandling(
          async () => {
            setUsers(await fetchUsers(currentSite ? { siteId: currentSite.id } : {}));
          },
          { errorMessage: t('errors.unableToLoadUserList'), showError: true }
        );
      } finally {
        setIsLoading(false);
      }
    };
    loadUsers();
  }, [withErrorHandling, t, currentSite]);

  const toggleCustomImageRole = async (user, isGranted) => {
    const usersBeforeChange = users;
    setUsers((previousUsers) =>
      previousUsers.map((candidate) => {
        if (candidate.id !== user.id) return candidate;
        const roles = candidate.roles || [];
        return {
          ...candidate,
          roles: isGranted
            ? [...roles, CUSTOM_IMAGE_ROLE_AS_SENT_BY_BACKEND]
            : roles.filter((role) => normalizeRole(role) !== CUSTOM_IMAGE_ROLE)
        };
      })
    );

    const isChanged = await withErrorHandling(
      async () => {
        await (isGranted ? assignCustomIsoRole(user.id) : removeCustomIsoRole(user.id));
        return true;
      },
      { errorMessage: t('userManagement.customImagesUpdateFailed'), showError: true }
    );

    if (!isChanged) {
      setUsers(usersBeforeChange);
      return;
    }

    showNotification(
      isGranted
        ? t('userManagement.customImagesGranted', { username: user.username })
        : t('userManagement.customImagesRevoked', { username: user.username }),
      isGranted ? 'success' : 'info'
    );
  };

  const visibleUsers = users.filter((user) => {
    if (searchTerm !== '' && !matchesSearch(user, searchTerm)) return false;
    if (roleFilter === ALL_ROLES) return true;
    return Array.isArray(user.roles) && user.roles.some((role) => role.toUpperCase() === roleFilter.toUpperCase());
  });

  const openForm = (user) => {
    setSelectedUser(user);
    setIsUserModalOpen(true);
  };

  const handleSaveUser = async (userData) => {
    const isUpdate = Boolean(userData.id);
    const savedUser = await withErrorHandling(
      () => (isUpdate ? updateUser(userData.id, userData) : createUser(userData)),
      {
        errorMessage: isUpdate
          ? t('userManagement.unableToUpdateUser', { username: userData.username })
          : t('userManagement.unableToCreateUser', { username: userData.username }),
        showError: true
      }
    );
    if (!savedUser) return;

    if (isUpdate) {
      setUsers(users.map((user) => (user.id === savedUser.id ? savedUser : user)));
      showNotification(t('userManagement.userUpdatedSuccess', { username: savedUser.username }));
    } else {
      setUsers([...users, savedUser]);
      showNotification(t('userManagement.userCreatedSuccess', { username: savedUser.username }));
    }
    setIsUserModalOpen(false);
  };

  const handleDeleteUser = async (userId) => {
    const userToDelete = users.find((user) => user.id === userId);
    const userName = userToDelete
      ? userToDelete.username || `${userToDelete.firstName} ${userToDelete.lastName}`
      : t('userManagement.selected');
    const isConfirmed = window.confirm(
      `${t('userManagement.confirmDeleteUser')} "${userName}"? ${t('userManagement.actionCannotBeUndone')}`
    );
    if (!isConfirmed) return;

    const isDeleted = await withErrorHandling(
      async () => {
        await deleteUser(userId);
        return true;
      },
      { errorMessage: t('userManagement.unableToDeleteUser', { username: userName }), showError: true }
    );

    if (isDeleted) {
      setUsers(users.filter((user) => user.id !== userId));
      setIsUserModalOpen(false);
      showNotification(t('userManagement.userDeletedSuccess', { username: userName }));
    }
  };

  const describeRole = (role) => {
    if (isGlobalAdminRole(role)) return t('userManagement.globalAdministrator');
    if (isSiteAdminRole(role)) {
      return t('userManagement.siteAdministratorOf', { site: role.slice(0, -SITE_ADMIN_ROLE_SUFFIX.length) });
    }
    return t('userManagement.user');
  };

  const roleOptions = [
    { value: ALL_ROLES, label: t('userManagement.allRoles') },
    { value: SiteRoles.USER, label: t('userManagement.user') },
    { value: SiteRoles.SITE_ADMIN, label: t('userManagement.siteAdministrator') },
    ...(isGlobalAdmin() ? [{ value: SiteRoles.GLOBAL_ADMIN, label: t('userManagement.globalAdministrator') }] : [])
  ];

  const roleIcons = {
    [SiteRoles.USER]: <IconUser size={16} color="var(--mantine-primary-color-filled)" />,
    [SiteRoles.SITE_ADMIN]: <IconUserShield size={16} color="var(--mantine-color-red-filled)" />,
    [SiteRoles.GLOBAL_ADMIN]: <IconShieldLock size={16} color="var(--mantine-color-yellow-filled)" />
  };

  const renderUserRows = () => {
    if (visibleUsers.length === 0) {
      return (
        <Table.Tr>
          <Table.Td colSpan={5}>
            <Text c="dimmed" ta="center" py="lg">
              {t('userManagement.noUsersFound')}
            </Text>
          </Table.Td>
        </Table.Tr>
      );
    }
    return visibleUsers.map((user) => {
      const isGranted = hasCustomImageRole(user);
      const permissionLabel = isGranted
        ? t('userManagement.revokeCustomImages')
        : t('userManagement.grantCustomImages');
      return (
        <Table.Tr key={user.id}>
          <Table.Td>
            <Group gap="sm" wrap="nowrap">
              <Avatar size={32} radius="xl" color="rack" variant="filled">
                {describeInitial(user)}
              </Avatar>
              <div>
                <Text size="sm" fw={600}>
                  {user.username}
                </Text>
                <Text size="xs" c="dimmed">
                  {user.firstName} {user.lastName}
                </Text>
              </div>
            </Group>
          </Table.Td>
          <Table.Td>{user.email}</Table.Td>
          <Table.Td>
            <Group gap={4}>
              {(user.roles || []).filter(isShownRole).map((role) => (
                <StatusPill key={role} color={describeRoleColor(role)}>
                  {describeRole(role)}
                </StatusPill>
              ))}
            </Group>
          </Table.Td>
          <Table.Td>
            <Center>
              <Tooltip label={permissionLabel}>
                <Switch
                  checked={isGranted}
                  aria-label={permissionLabel}
                  onChange={(changeEvent) => toggleCustomImageRole(user, changeEvent.currentTarget.checked)}
                />
              </Tooltip>
            </Center>
          </Table.Td>
          <Table.Td>
            <Group gap={4} justify="flex-end" wrap="nowrap">
              <Tooltip label={t('userManagement.editUser')}>
                <ActionIcon variant="subtle" aria-label={t('userManagement.editUser')} onClick={() => openForm(user)}>
                  <IconPencil size={18} />
                </ActionIcon>
              </Tooltip>
              <Tooltip label={t('userManagement.delete')}>
                <ActionIcon
                  variant="subtle"
                  color="red"
                  aria-label={t('userManagement.delete')}
                  onClick={() => handleDeleteUser(user.id)}
                >
                  <IconTrash size={18} />
                </ActionIcon>
              </Tooltip>
            </Group>
          </Table.Td>
        </Table.Tr>
      );
    });
  };

  return (
    <div>
      <div className={classes.sectionHeader}>
        <Title order={2} size="h3">
          {t('userManagement.title')}
        </Title>
        <Button leftSection={<IconPlus size={18} />} onClick={() => openForm(null)}>
          {t('userManagement.addUser')}
        </Button>
      </div>

      <div className={classes.toolbar}>
        <TextInput
          className={classes.grow}
          placeholder={t('userManagement.searchUsers')}
          aria-label={t('userManagement.searchUsers')}
          leftSection={<IconSearch size={16} />}
          value={searchTerm}
          onChange={(changeEvent) => setSearchTerm(changeEvent.currentTarget.value)}
        />
        <Select
          w={240}
          aria-label={t('userManagement.role')}
          leftSection={roleIcons[roleFilter] || <IconFilter size={16} />}
          allowDeselect={false}
          data={roleOptions}
          value={roleFilter}
          onChange={(role) => setRoleFilter(role ?? ALL_ROLES)}
          renderOption={({ option }) => (
            <Group gap="xs">
              {roleIcons[option.value]}
              {option.label}
            </Group>
          )}
        />
      </div>

      {isLoading ? (
        <Center py="xl">
          <Loader />
        </Center>
      ) : (
        <Paper withBorder>
          <Table.ScrollContainer minWidth={650}>
            <Table highlightOnHover verticalSpacing="sm">
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('userManagement.username')}</Table.Th>
                  <Table.Th>{t('userManagement.email')}</Table.Th>
                  <Table.Th>{t('userManagement.role')}</Table.Th>
                  <Table.Th>
                    <Group gap={6} justify="center" wrap="nowrap">
                      <IconDisc size={16} />
                      {t('userManagement.customOperatingSystemImages')}
                    </Group>
                  </Table.Th>
                  <Table.Th ta="right">{t('userManagement.actions')}</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>{renderUserRows()}</Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Paper>
      )}

      <UserForm
        open={isUserModalOpen}
        onClose={() => setIsUserModalOpen(false)}
        user={selectedUser}
        onSave={handleSaveUser}
        onDelete={handleDeleteUser}
      />

      <StatusToast
        message={notification?.message}
        severity={notification?.severity}
        onClose={() => setNotification(null)}
      />
    </div>
  );
};

export default UserManagement;
