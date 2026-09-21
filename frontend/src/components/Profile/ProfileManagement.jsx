import React, { useContext, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Accordion,
  ActionIcon,
  Avatar,
  Button,
  Center,
  CopyButton,
  Group,
  Loader,
  Paper,
  PasswordInput,
  SimpleGrid,
  Stack,
  Text,
  TextInput,
  Title,
  Tooltip
} from '@mantine/core';
import { IconCheck, IconCopy, IconDeviceFloppy, IconKey, IconPencil, IconX } from '@tabler/icons-react';
import { AuthContext } from '../../context/AuthContext';
import { updateProfile } from '../../services/userService';
import useApiError from '../../hooks/useApiError';
import { SiteRoles } from '../../services/siteService';
import StatusPill from '../Common/StatusPill';
import SshKeyWallet from './SshKeyWallet';
import StatusToast from '../Common/StatusToast';
import classes from './Profile.module.css';

const COPIED_FEEDBACK_MILLISECONDS = 2000;
const SSH_KEYS_SECTION = 'sshKeys';

const ROLE_APPEARANCE = {
  [SiteRoles.GLOBAL_ADMIN]: { color: 'yellow', labelKey: 'userManagement.globalAdministrator' },
  [SiteRoles.SITE_ADMIN]: { color: 'red', labelKey: 'userManagement.siteAdministrator' },
  [SiteRoles.USER]: { color: 'rack', labelKey: 'userManagement.user' }
};

const buildProfileFields = (user) => ({
  firstName: user?.firstName || '',
  lastName: user?.lastName || '',
  email: user?.email || '',
  password: '',
  confirmPassword: ''
});

const ProfileManagement = () => {
  const { t } = useTranslation();
  const { currentUser, setCurrentUser, loading, getUserHighestRole } = useContext(AuthContext);
  const { withErrorHandling } = useApiError();
  const [isEditing, setIsEditing] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [notification, setNotification] = useState(null);
  const [passwordError, setPasswordError] = useState('');
  const [profileFields, setProfileFields] = useState(buildProfileFields(null));

  useEffect(() => {
    setProfileFields(buildProfileFields(currentUser));
  }, [currentUser]);

  const showNotification = (message, severity = 'success') => setNotification({ message, severity });

  const updateField = (name) => (changeEvent) => {
    const { value } = changeEvent.currentTarget;
    setProfileFields((previous) => ({ ...previous, [name]: value }));
    if (name === 'password' || name === 'confirmPassword') setPasswordError('');
  };

  const toggleEditing = () => {
    if (isEditing) {
      setProfileFields(buildProfileFields(currentUser));
      setPasswordError('');
    }
    setIsEditing(!isEditing);
  };

  const handleSubmit = async (submitEvent) => {
    submitEvent.preventDefault();
    if (profileFields.password && profileFields.password !== profileFields.confirmPassword) {
      setPasswordError(t('profile.passwordsDoNotMatch'));
      return;
    }
    setIsSaving(true);
    try {
      const { firstName, lastName, email, password } = profileFields;
      const savedUser = await withErrorHandling(
        () => updateProfile({ firstName, lastName, email, ...(password && { password }) }),
        { errorMessage: t('profile.unableToUpdateProfile'), showError: true }
      );
      if (savedUser && savedUser.id) {
        setCurrentUser({ ...currentUser, firstName, lastName, email, ...savedUser });
        setIsEditing(false);
        showNotification(t('profile.profileUpdatedSuccess'));
      }
    } finally {
      setIsSaving(false);
    }
  };

  if (loading) {
    return (
      <Center p="xl">
        <Loader />
      </Center>
    );
  }

  if (!currentUser) {
    return (
      <div className={classes.page}>
        <Text c="red" size="lg">
          {t('profile.userNotAuthenticated')}
        </Text>
      </div>
    );
  }

  const role = ROLE_APPEARANCE[getUserHighestRole()] || ROLE_APPEARANCE[SiteRoles.USER];
  const userId = String(currentUser.keycloakId || currentUser.id);

  return (
    <div className={classes.page}>
      <Paper withBorder p="lg">
        <Group justify="space-between" mb="lg">
          <Title order={1} size="h2">
            {t('profile.title')}
          </Title>
          <Button
            variant={isEditing ? 'default' : 'filled'}
            leftSection={isEditing ? <IconX size={16} /> : <IconPencil size={16} />}
            onClick={toggleEditing}
            disabled={isSaving}
          >
            {isEditing ? t('profile.cancel') : t('profile.editProfile')}
          </Button>
        </Group>

        <form onSubmit={handleSubmit} className={classes.layout}>
          <div className={classes.identity}>
            <Avatar size={120} radius={120} color="gray" variant="light" fz={48}>
              {currentUser.avatar || 'U'}
            </Avatar>
            <Paper withBorder p="md" w="100%">
              <Stack gap="md">
                <Group justify="space-between">
                  <Text size="sm" c="dimmed" fw={500}>
                    {t('profile.role')}
                  </Text>
                  <StatusPill color={role.color}>{t(role.labelKey)}</StatusPill>
                </Group>
                <div className={classes.userIdBox}>
                  <div>
                    <Text size="sm" c="dimmed" fw={500}>
                      {t('profile.userId')}
                    </Text>
                    <Text className={classes.userId}>{userId}</Text>
                  </div>
                  <CopyButton value={userId} timeout={COPIED_FEEDBACK_MILLISECONDS}>
                    {({ copied, copy }) => (
                      <Tooltip label={copied ? t('profile.userIdCopied') : t('profile.copyUserId')}>
                        <ActionIcon
                          variant="subtle"
                          color={copied ? 'teal' : 'gray'}
                          aria-label={t('profile.copyUserId')}
                          onClick={copy}
                        >
                          {copied ? <IconCheck size={16} /> : <IconCopy size={16} />}
                        </ActionIcon>
                      </Tooltip>
                    )}
                  </CopyButton>
                </div>
                <div>
                  <Text size="sm" c="dimmed" fw={500}>
                    {t('profile.username')}
                  </Text>
                  <Text>{currentUser.username || currentUser.name || ''}</Text>
                </div>
              </Stack>
            </Paper>
          </div>

          <Stack gap="sm">
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              <TextInput
                label={t('profile.firstName')}
                value={profileFields.firstName}
                onChange={updateField('firstName')}
                readOnly={!isEditing}
              variant={isEditing ? 'default' : 'filled'}
                required={isEditing}
              />
              <TextInput
                label={t('profile.lastName')}
                value={profileFields.lastName}
                onChange={updateField('lastName')}
                readOnly={!isEditing}
              variant={isEditing ? 'default' : 'filled'}
                required={isEditing}
              />
            </SimpleGrid>
            <TextInput
              type="email"
              label={t('profile.email')}
              value={profileFields.email}
              onChange={updateField('email')}
              readOnly={!isEditing}
              variant={isEditing ? 'default' : 'filled'}
              required={isEditing}
            />

            {isEditing && (
              <>
                <PasswordInput
                  label={t('profile.newPassword')}
                  value={profileFields.password}
                  onChange={updateField('password')}
                  error={passwordError}
                />
                {profileFields.password && (
                  <PasswordInput
                    label={t('profile.confirmPassword')}
                    value={profileFields.confirmPassword}
                    onChange={updateField('confirmPassword')}
                    error={passwordError}
                  />
                )}
              </>
            )}

            <Accordion variant="contained" defaultValue={SSH_KEYS_SECTION} mt="sm">
              <Accordion.Item value={SSH_KEYS_SECTION}>
                <Accordion.Control icon={<IconKey size={18} />}>{t('profile.sshKeyManagement')}</Accordion.Control>
                <Accordion.Panel>
                  <SshKeyWallet onNotify={showNotification} />
                </Accordion.Panel>
              </Accordion.Item>
            </Accordion>

            {isEditing && (
              <Group justify="flex-end" mt="sm">
                <Button type="submit" leftSection={<IconDeviceFloppy size={16} />} loading={isSaving}>
                  {t('profile.saveChanges')}
                </Button>
              </Group>
            )}
          </Stack>
        </form>
      </Paper>

      <StatusToast
        message={notification?.message}
        severity={notification?.severity}
        onClose={() => setNotification(null)}
      />
    </div>
  );
};

export default ProfileManagement;
