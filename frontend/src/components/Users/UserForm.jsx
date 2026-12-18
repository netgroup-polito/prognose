import React, { useContext, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ActionIcon,
  Button,
  Checkbox,
  CopyButton,
  Group,
  Modal,
  MultiSelect,
  PasswordInput,
  Pill,
  Select,
  SimpleGrid,
  Stack,
  Text,
  TextInput,
  Tooltip
} from '@mantine/core';
import { IconCheck, IconCopy, IconKey, IconShieldLock, IconUser, IconUserShield } from '@tabler/icons-react';
import { SiteRoles } from '../../services/siteService';
import { fetchUserSites } from '../../services/userService';
import { AuthContext } from '../../context/AuthContext';
import { useSite } from '../../context/SiteContext';
import useApiError from '../../hooks/useApiError';

const SITE_ADMIN_ROLE_SUFFIX = '_site_admin';
const GENERATED_PASSWORD_LENGTH = 12;
const COPIED_FEEDBACK_MILLISECONDS = 2000;
const PASSWORD_CHARACTER_GROUPS = [
  'abcdefghijklmnopqrstuvwxyz',
  'ABCDEFGHIJKLMNOPQRSTUVWXYZ',
  '0123456789',
  '!@#$%^&*()_+[]{}|;:,.<>?'
];

const EMPTY_FORM = {
  username: '',
  email: '',
  firstName: '',
  lastName: '',
  password: '',
  avatar: '',
  siteIds: [],
  baseRole: SiteRoles.USER,
  siteAdminRoles: []
};

const SITES_STATE = {
  NOT_NEEDED: 'notNeeded',
  LOADING: 'loading',
  LOADED: 'loaded',
  FAILED: 'failed'
};

const ROLE_ICONS = {
  [SiteRoles.USER]: <IconUser size={16} color="var(--mantine-primary-color-filled)" />,
  [SiteRoles.SITE_ADMIN]: <IconUserShield size={16} color="var(--mantine-color-red-filled)" />,
  [SiteRoles.GLOBAL_ADMIN]: <IconShieldLock size={16} color="var(--mantine-color-yellow-filled)" />
};

const pickRandomCharacter = (characters) => {
  const [randomNumber] = window.crypto.getRandomValues(new Uint32Array(1));
  return characters.charAt(randomNumber % characters.length);
};

const generatePassword = () => {
  const allCharacters = PASSWORD_CHARACTER_GROUPS.join('');
  const oneOfEachGroup = PASSWORD_CHARACTER_GROUPS.map(pickRandomCharacter);
  const remaining = Array.from({ length: GENERATED_PASSWORD_LENGTH - oneOfEachGroup.length }, () =>
    pickRandomCharacter(allCharacters)
  );
  const characters = [...oneOfEachGroup, ...remaining];
  for (let index = characters.length - 1; index > 0; index -= 1) {
    const [randomNumber] = window.crypto.getRandomValues(new Uint32Array(1));
    const swapIndex = randomNumber % (index + 1);
    [characters[index], characters[swapIndex]] = [characters[swapIndex], characters[index]];
  }
  return characters.join('');
};

const describeExistingRoles = (roles) => {
  if (!Array.isArray(roles)) return { baseRole: SiteRoles.USER, siteAdminRoles: [] };
  if (roles.includes(SiteRoles.GLOBAL_ADMIN)) return { baseRole: SiteRoles.GLOBAL_ADMIN, siteAdminRoles: [] };
  const siteAdminRoles = roles.filter((role) => role.endsWith(SITE_ADMIN_ROLE_SUFFIX));
  return {
    baseRole: siteAdminRoles.length > 0 ? SiteRoles.SITE_ADMIN : SiteRoles.USER,
    siteAdminRoles
  };
};

const buildRoles = (baseRole, siteAdminRoles) => {
  if (baseRole === SiteRoles.GLOBAL_ADMIN) return [SiteRoles.GLOBAL_ADMIN, SiteRoles.USER];
  if (baseRole === SiteRoles.SITE_ADMIN) return [...siteAdminRoles, SiteRoles.USER];
  return [SiteRoles.USER];
};

const UserForm = ({ open, onClose, user, onSave, onDelete }) => {
  const { t } = useTranslation();
  const { isGlobalAdmin } = useContext(AuthContext);
  const { sites, getManageableSites } = useSite();
  const { withErrorHandling } = useApiError();
  const offeredSites = isGlobalAdmin() ? sites : getManageableSites();
  const preselectedSiteIds = isGlobalAdmin() ? '' : offeredSites.map((site) => site.id).join(',');
  const [formData, setFormData] = useState(EMPTY_FORM);
  const [errors, setErrors] = useState({});
  const [isSaving, setIsSaving] = useState(false);
  const [memberSites, setMemberSites] = useState([]);
  const [sitesState, setSitesState] = useState(SITES_STATE.NOT_NEEDED);

  useEffect(() => {
    setErrors({});
    if (!user) {
      setFormData({ ...EMPTY_FORM, siteIds: preselectedSiteIds ? preselectedSiteIds.split(',') : [] });
      return;
    }
    setFormData({
      id: user.id,
      username: user.username || user.name || '',
      email: user.email || '',
      firstName: user.firstName || '',
      lastName: user.lastName || '',
      password: '',
      avatar: user.avatar || '',
      siteIds: [],
      ...describeExistingRoles(user.roles)
    });
  }, [user, open, preselectedSiteIds]);

  useEffect(() => {
    setMemberSites([]);
    if (!user || !open || !isGlobalAdmin()) {
      setSitesState(SITES_STATE.NOT_NEEDED);
      return undefined;
    }
    let isCurrent = true;
    setSitesState(SITES_STATE.LOADING);
    withErrorHandling(() => fetchUserSites(user.id), {
      errorMessage: t('userManagement.unableToLoadUserSites', { username: user.username }),
      showError: true
    }).then((userSites) => {
      if (!isCurrent) return;
      if (!Array.isArray(userSites)) {
        setSitesState(SITES_STATE.FAILED);
        return;
      }
      setMemberSites(userSites);
      setFormData((previous) => ({ ...previous, siteIds: userSites.map((site) => site.id) }));
      setSitesState(SITES_STATE.LOADED);
    });
    return () => {
      isCurrent = false;
    };
  }, [user, open, isGlobalAdmin, withErrorHandling, t]);

  const updateField = (name, value) => {
    setFormData((previous) => ({ ...previous, [name]: value }));
    if (errors[name]) setErrors((previous) => ({ ...previous, [name]: undefined }));
  };

  const changeBaseRole = (baseRole) =>
    setFormData((previous) => ({
      ...previous,
      baseRole,
      siteAdminRoles: baseRole === SiteRoles.SITE_ADMIN ? previous.siteAdminRoles : []
    }));

  const toggleSiteAdministration = (siteName) => {
    const role = `${siteName}${SITE_ADMIN_ROLE_SUFFIX}`;
    setFormData((previous) => ({
      ...previous,
      siteAdminRoles: previous.siteAdminRoles.includes(role)
        ? previous.siteAdminRoles.filter((candidate) => candidate !== role)
        : [...previous.siteAdminRoles, role]
    }));
  };

  const canChooseSites = formData.id ? isGlobalAdmin() : offeredSites.length > 0;
  const sendsSites = canChooseSites && (!formData.id || sitesState === SITES_STATE.LOADED);
  const siteOptions = [
    ...offeredSites,
    ...memberSites.filter((memberSite) => !offeredSites.some((site) => site.id === memberSite.id))
  ].map((site) => ({ value: site.id, label: site.name }));

  const describeRequired = (fieldKey) => `${t(fieldKey)} ${t('common.isRequired')}`;

  const validateForm = () => {
    const newErrors = {};
    if (!formData.username) newErrors.username = describeRequired('userManagement.username');
    if (!formData.email) {
      newErrors.email = describeRequired('userManagement.email');
    } else if (!/\S+@\S+\.\S+/.test(formData.email)) {
      newErrors.email = t('userManagement.invalidEmail');
    }
    if (!formData.firstName) newErrors.firstName = describeRequired('userManagement.firstName');
    if (!formData.lastName) newErrors.lastName = describeRequired('userManagement.lastName');
    if (!formData.id && !formData.password) newErrors.password = t('userManagement.passwordRequiredForNewUsers');
    if (formData.baseRole === SiteRoles.SITE_ADMIN && formData.siteAdminRoles.length === 0) {
      newErrors.siteAdminRoles = t('userManagement.selectAtLeastOneSite');
    }
    if (sendsSites && formData.siteIds.length === 0) newErrors.siteIds = t('userManagement.memberOfSitesRequired');
    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleSubmit = async () => {
    if (!validateForm()) return;
    const { baseRole, siteAdminRoles, password, siteIds, ...userFields } = formData;
    const generatedInitials = `${formData.firstName.charAt(0)}${formData.lastName.charAt(0)}`.toUpperCase();
    const userData = {
      ...userFields,
      ...(password ? { password } : {}),
      avatar: formData.avatar || generatedInitials,
      roles: buildRoles(baseRole, siteAdminRoles),
      ...(sendsSites ? { siteIds } : {})
    };

    setIsSaving(true);
    try {
      await onSave(userData);
    } finally {
      setIsSaving(false);
    }
  };

  const roleOptions = [
    { value: SiteRoles.USER, label: t('userManagement.user') },
    { value: SiteRoles.SITE_ADMIN, label: t('userManagement.siteAdministrator') },
    ...(isGlobalAdmin() ? [{ value: SiteRoles.GLOBAL_ADMIN, label: t('userManagement.globalAdministrator') }] : [])
  ];

  const renderTextField = (name, labelKey, extraProps = {}) => (
    <TextInput
      label={t(labelKey)}
      required
      value={formData[name]}
      onChange={(changeEvent) => updateField(name, changeEvent.currentTarget.value)}
      error={errors[name]}
      {...extraProps}
    />
  );

  return (
    <Modal
      opened={open}
      onClose={onClose}
      size="lg"
      title={formData.id ? t('userManagement.editUser') : t('userManagement.newUser')}
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      <Stack gap="sm">
        {renderTextField('username', 'userManagement.username', { 'data-autofocus': true })}
        {renderTextField('email', 'userManagement.email', { type: 'email' })}
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          {renderTextField('firstName', 'userManagement.firstName')}
          {renderTextField('lastName', 'userManagement.lastName')}
        </SimpleGrid>

        <Group align="flex-end" gap="xs" wrap="nowrap">
          <PasswordInput
            flex={1}
            label={formData.id ? t('userManagement.keepCurrentPassword') : t('userManagement.password')}
            required={!formData.id}
            value={formData.password}
            onChange={(changeEvent) => updateField('password', changeEvent.currentTarget.value)}
            error={errors.password}
          />
          <Tooltip label={t('userManagement.generatePassword')}>
            <ActionIcon
              variant="default"
              size="input-md"
              aria-label={t('userManagement.generatePassword')}
              onClick={() => updateField('password', generatePassword())}
            >
              <IconKey size={18} />
            </ActionIcon>
          </Tooltip>
          <CopyButton value={formData.password} timeout={COPIED_FEEDBACK_MILLISECONDS}>
            {({ copied, copy }) => (
              <Tooltip label={copied ? t('userManagement.passwordCopied') : t('userManagement.copyPassword')}>
                <ActionIcon
                  variant="default"
                  size="input-md"
                  color={copied ? 'teal' : undefined}
                  aria-label={t('userManagement.copyPassword')}
                  disabled={!formData.password}
                  onClick={copy}
                >
                  {copied ? <IconCheck size={18} /> : <IconCopy size={18} />}
                </ActionIcon>
              </Tooltip>
            )}
          </CopyButton>
        </Group>

        <Select
          label={t('userManagement.role')}
          required
          allowDeselect={false}
          data={roleOptions}
          value={formData.baseRole}
          onChange={changeBaseRole}
          leftSection={ROLE_ICONS[formData.baseRole]}
          renderOption={({ option }) => (
            <Group gap="xs">
              {ROLE_ICONS[option.value]}
              {option.label}
            </Group>
          )}
        />

        {formData.baseRole === SiteRoles.SITE_ADMIN && (
          <Stack gap="xs">
            <Text size="sm" fw={500}>
              {t('userManagement.selectSitesForAdmin')}
            </Text>
            {errors.siteAdminRoles && (
              <Text size="xs" c="red">
                {errors.siteAdminRoles}
              </Text>
            )}
            {getManageableSites().map((site) => (
              <Checkbox
                key={site.id}
                label={site.name}
                checked={formData.siteAdminRoles.includes(`${site.name}${SITE_ADMIN_ROLE_SUFFIX}`)}
                onChange={() => toggleSiteAdministration(site.name)}
              />
            ))}
            {formData.siteAdminRoles.length > 0 && (
              <>
                <Text size="sm" fw={500} mt="xs">
                  {t('userManagement.selectedSiteRoles')}
                </Text>
                <Pill.Group>
                  {formData.siteAdminRoles.map((role) => {
                    const siteName = role.replace(SITE_ADMIN_ROLE_SUFFIX, '');
                    return (
                      <Pill key={role} withRemoveButton onRemove={() => toggleSiteAdministration(siteName)}>
                        {siteName}
                      </Pill>
                    );
                  })}
                </Pill.Group>
              </>
            )}
          </Stack>
        )}

        {canChooseSites && (
          <MultiSelect
            label={t('userManagement.memberOfSites')}
            description={t('userManagement.memberOfSitesDescription')}
            placeholder={formData.siteIds.length === 0 ? t('userManagement.memberOfSitesPlaceholder') : undefined}
            required
            data={siteOptions}
            value={formData.siteIds}
            onChange={(siteIds) => updateField('siteIds', siteIds)}
            disabled={Boolean(formData.id) && sitesState !== SITES_STATE.LOADED}
            error={
              errors.siteIds ||
              (Boolean(formData.id) && sitesState === SITES_STATE.FAILED ? t('userManagement.memberOfSitesUnavailable') : undefined)
            }
            searchable
            clearable
          />
        )}

        <TextInput
          label={t('userManagement.avatarInitials')}
          description={t('userManagement.autoGenerateInitials')}
          value={formData.avatar}
          onChange={(changeEvent) => updateField('avatar', changeEvent.currentTarget.value)}
        />
      </Stack>

      <Group mt="lg" gap="xs">
        {formData.id && (
          <Button variant="subtle" color="red" onClick={() => onDelete(formData.id)} disabled={isSaving}>
            {t('common.delete')}
          </Button>
        )}
        <Group gap="xs" ml="auto">
          <Button variant="default" onClick={onClose} disabled={isSaving}>
            {t('common.cancel')}
          </Button>
          <Button onClick={handleSubmit} loading={isSaving}>
            {formData.id ? t('common.update') : t('common.confirm')}
          </Button>
        </Group>
      </Group>
    </Modal>
  );
};

export default UserForm;
