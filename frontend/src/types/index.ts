export interface User {
  id: string;
  email: string;
  name: string;
  avatar_url: string | null;
  username?: string | null;
  bio?: string | null;
  location: string | null;
  headline: string | null;
  open_to_work: string;
  provider: string;
  is_admin: boolean;
  mfa_enabled: boolean;
  email_verified: boolean;
  email_verified_at: string | null;
  newsletter_opt_in: boolean;
  newsletter_opt_in_at: string | null;
  is_one_time_supporter: boolean;
  is_subscriber: boolean;
  supporter_since: string | null;
  terms_accepted_at?: string | null;
  terms_version?: string | null;
  created_at: string;
  updated_at: string;
}

export interface AdminActivityCounts {
  wins: number;
  jobs: number;
  certifications: number;
  certifications_passed: number;
  skills: number;
  evidence: number;
  badges: number;
}

export interface AdminGamificationSummary {
  total_points: number;
  level: number;
  level_title: string;
  current_streak: number;
  longest_streak: number;
  last_active_on: string | null;
}

export interface AdminRecentWin {
  id: string;
  title: string;
  category: string;
  occurred_on: string;
}

export interface AdminRecentJob {
  id: string;
  company: string;
  title: string;
  start_date: string;
  end_date: string | null;
}

export interface AdminRecentCert {
  id: string;
  name: string;
  provider: string;
  status: string;
  earned_date: string | null;
}

export interface AdminRecentSkill {
  id: string;
  name: string;
  category: string | null;
  proficiency: number;
}

export interface AdminCustomDomain {
  domain: string;
  status: string;
  ssl_status: string;
}

export interface AdminUserDetail {
  user: User;
  counts: AdminActivityCounts;
  gamification: AdminGamificationSummary;
  linked_accounts: PublicLinkedAccount[];
  custom_domain?: AdminCustomDomain | null;
  recent: {
    wins: AdminRecentWin[];
    jobs: AdminRecentJob[];
    certifications: AdminRecentCert[];
    skills: AdminRecentSkill[];
  };
}

export interface AuthProvidersResponse {
  providers: string[];
  registration_enabled: boolean;
}

export interface Win {
  id: string;
  user_id: string;
  title: string;
  description: string | null;
  occurred_on: string;
  category: string;
  tags: Tag[];
  job_id: string | null;
  job: WinJob | null;
  // Saving fields are only set on cost_saving wins. Amounts are integer minor units.
  saving_minor: number | null;
  saving_currency: string | null;
  saving_period: SavingPeriod | null;
  created_at: string;
  updated_at: string;
}

export type SavingPeriod = "one_off" | "annual";

export interface WinJob {
  id: string;
  title: string;
  company: string;
}

// Body for POST and PUT /wins. On update an absent field is left unchanged and an
// explicit null clears it.
export interface WinPayload {
  title?: string;
  description?: string;
  occurred_on?: string;
  category?: string;
  tag_ids?: string[];
  job_id?: string | null;
  saving_minor?: number | null;
  saving_currency?: string | null;
  saving_period?: SavingPeriod | null;
}

export interface Tag {
  id: string;
  name: string;
  colour: string;
}

export interface Job {
  id: string;
  user_id: string;
  company: string;
  title: string;
  start_date: string;
  end_date: string | null;
  employment_type: string;
  transition_type: string | null;
  location: string | null;
  work_mode: string;
  responsibilities: string | null;
  notes: string | null;
  sort_order: number;
  created_at: string;
  updated_at: string;
}

// Per user working time used to turn day, hour and week rates into yearly
// figures. hours_per_year may have one decimal place (e.g. 1462.5).
export interface WorkingTime {
  days_per_year: number;
  hours_per_year: number;
  weeks_per_year: number;
}

export type PayBasis = "annual" | "monthly" | "weekly" | "daily" | "hourly" | "one_off";

// Amounts are integers in minor units (for example pennies), matching the
// backend, so totals stay exact. Convert to/from major units at the UI edge.
export interface CompensationAmounts {
  base: number;
  bonus: number;
  equity: number;
  other: number;
  note?: string | null;
}

export interface Compensation {
  id: string;
  job_id: string;
  effective_date: string;
  currency: string;
  pay_basis: PayBasis;
  amounts: CompensationAmounts;
  created_at: string;
  updated_at: string;
}

export type ApplicationStatus =
  | "wishlist"
  | "applied"
  | "screen"
  | "interview"
  | "offer"
  | "accepted"
  | "rejected";

export interface Application {
  id: string;
  user_id: string;
  company: string;
  title: string;
  status: ApplicationStatus;
  location: string | null;
  work_mode: string | null;
  job_url: string | null;
  source: string | null;
  salary: string | null;
  applied_date: string | null;
  notes: string | null;
  sort_order: number;
  created_at: string;
  updated_at: string;
}

export interface Certification {
  id: string;
  user_id: string;
  name: string;
  provider: string;
  status: "planning" | "studying" | "scheduled" | "passed" | "expired";
  earned_date: string | null;
  expiry_date: string | null;
  cost: number | null;
  currency: string;
  credential_url: string | null;
  study_notes: string | null;
  study_progress: number;
  created_at: string;
  updated_at: string;
}

export interface Skill {
  id: string;
  user_id: string;
  name: string;
  category: string | null;
  proficiency: number;
  notes: string | null;
  evidence: SkillEvidence[];
  created_at: string;
  updated_at: string;
}

export interface SkillEvidence {
  id: string;
  skill_id: string;
  evidence_type: "win" | "certification" | "job";
  evidence_id: string;
  created_at: string;
}

export interface PaginatedResponse<T> {
  data: T[];
  total: number;
}

export interface Badge {
  id: string;
  name: string;
  description: string | null;
  icon: string;
  colour: string;
  tier: "bronze" | "silver" | "gold";
  condition_type: "count" | "streak" | "action";
  condition_config: Record<string, unknown>;
  is_default: boolean;
  earned: boolean;
  awarded_at: string | null;
  created_at: string;
}

export interface GamificationProgress {
  total_points: number;
  level: number;
  level_title: string;
  next_level: number;
  next_level_at: number;
  badges_earned: number;
  current_streak: number;
  longest_streak: number;
}

export interface HeatmapEntry {
  date: string;
  count: number;
}

export interface UserStreak {
  current_streak: number;
  longest_streak: number;
  last_active_on: string | null;
}

export interface Award {
  type: "badge" | "level_up";
  badge?: Badge;
  level?: number;
  level_title?: string;
}

export interface ProfileVisibility {
  jobs: boolean;
  certifications: boolean;
  skills: boolean;
  wins: boolean;
  badges: boolean;
}

export interface ProfileSettings {
  name: string;
  username: string | null;
  bio: string | null;
  location: string | null;
  headline: string | null;
  open_to_work: string;
  profile_visibility: ProfileVisibility;
}

export interface PublicProfile {
  name: string;
  bio: string | null;
  location: string | null;
  headline: string | null;
  open_to_work: string;
  avatar_url: string | null;
  is_staff: boolean;
  is_supporter: boolean;
  is_custom_domain?: boolean;
  accent_colour?: string;
  linked_accounts: PublicLinkedAccount[];
  level: number;
  level_title: string;
  badges: Badge[];
  jobs?: Job[];
  certifications?: Certification[];
  skills?: Skill[];
  wins?: Win[];
}

export interface JobPreview {
  company: string;
  title: string;
  start_date: string;
  end_date?: string;
  employment_type?: string;
  location?: string;
  work_mode?: string;
  responsibilities?: string;
  notes?: string;
}

export interface CertPreview {
  name: string;
  provider: string;
  status?: string;
  earned_date?: string;
  expiry_date?: string;
  credential_url?: string;
}

export interface SkillPreview {
  name: string;
  category?: string;
  proficiency?: number;
}

export interface WinPreview {
  title: string;
  description?: string;
  occurred_on?: string;
  category?: string;
}

export interface ImportPreview {
  source: string;
  profile?: { name: string; bio: string };
  jobs: JobPreview[];
  certifications: CertPreview[];
  skills: SkillPreview[];
  wins: WinPreview[];
  warnings: string[];
}

export interface ImportResult {
  jobs_created: number;
  certifications_created: number;
  skills_created: number;
  wins_created: number;
  profile_updated: boolean;
}

export interface CompanyResult {
  name: string;
  source: "user" | "companies_house";
  company_number?: string;
  status?: string;
}

export interface JobTitleResult {
  title: string;
  source: "user" | "common";
}

export interface CertSearchResult {
  name: string;
  provider: string;
  source: "user" | "common";
}

export interface SkillSearchResult {
  name: string;
  category: string;
  source: "user" | "common";
}

export interface LinkedAccount {
  id: string;
  provider: "linkedin" | "github" | "website";
  profile_url: string;
  verified: boolean;
  verify_token?: string;
  verified_at: string | null;
  created_at: string;
}

export interface PublicLinkedAccount {
  provider: "linkedin" | "github" | "website";
  profile_url: string;
  verified: boolean;
  verified_at: string | null;
}

export interface LocationResult {
  label: string;
  source: "user" | "photon";
}

export interface MFAStatus {
  enabled: boolean;
  methods: string[];
  passkey_count: number;
  backup_codes_remaining: number;
}

export interface PasskeyInfo {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string | null;
}

export interface CustomDomain {
  id: string;
  domain: string;
  status: "pending" | "active" | "failed";
  ssl_status: string;
  accent_colour: string;
  cname_target: string;
  created_at: string;
  verified_at: string | null;
}

export type NotificationType =
  | "cert_expiry_90"
  | "cert_expiry_30"
  | "cert_expiry_7"
  | "cert_expired";

export interface Notification {
  id: string;
  type: NotificationType;
  title: string;
  body: string;
  related_certification_id?: string | null;
  reminder_for_date?: string | null;
  read_at?: string | null;
  created_at: string;
}

export interface NotificationListResponse {
  notifications: Notification[];
  total: number;
}

export interface NotificationPreferences {
  enabled: boolean;
  remind_90: boolean;
  remind_30: boolean;
  remind_7: boolean;
  channel_email: boolean;
  channel_in_app: boolean;
}

// Review packets. Shapes follow docs/superpowers/specs/2026-11-09-review-packet-api-contract.md.

export type PacketTemplate = "brag_doc" | "by_tag" | "chronological";

export type PeriodPreset = "current_job" | "last_quarter" | "last_6_months" | "custom";

export type PacketSourceType = "win" | "certification" | "skill";

export type CertificationStatus = Certification["status"];

export interface PacketDocumentItem {
  id: string;
  title: string;
  description: string | null;
  occurred_on: string;
  category: string;
  tags: string[];
  note: string | null;
}

export interface PacketDocumentSection {
  key: string;
  title: string;
  items: PacketDocumentItem[];
}

export interface PacketDocumentCertification {
  id: string;
  name: string;
  provider: string;
  status: CertificationStatus;
  earned_date: string | null;
}

export interface PacketDocumentSkill {
  id: string;
  name: string;
  evidence: string[];
}

export interface PacketDocument {
  title: string;
  sender_name: string;
  period_start: string;
  period_end: string;
  template: PacketTemplate;
  intro: string;
  goals: string;
  updated_on: string | null;
  highlights: PacketDocumentItem[];
  sections: PacketDocumentSection[];
  certifications: PacketDocumentCertification[];
  skills: PacketDocumentSkill[];
}

export interface PacketLinkCounts {
  active: number;
  expired: number;
  revoked: number;
}

export interface PacketDrift {
  edited: number;
  added: number;
  deleted: number;
}

export interface PacketSummary {
  id: string;
  title: string;
  period_start: string;
  period_end: string;
  period_preset: PeriodPreset;
  template: PacketTemplate;
  item_count: number;
  created_at: string;
  updated_at: string;
  content_updated_at: string | null;
  links: PacketLinkCounts;
  any_active_opened: boolean;
  drift_count: number;
  /** Owner only. Set when the packet is limited to one role that still exists. */
  role_job_id: string | null;
  /** "Title, Company" of the live role, or the snapshot taken on save once it is deleted. */
  role_label: string | null;
  /** The packet was limited to a role that has since been deleted. */
  role_deleted: boolean;
}

export interface PacketWinContent {
  title: string;
  description: string | null;
  occurred_on: string;
  category: string;
  tags: { id: string; name: string }[];
}

export interface PacketCertificationContent {
  name: string;
  provider: string;
  status: CertificationStatus;
  earned_date: string | null;
}

export interface PacketEvidenceRef {
  source_type: "win" | "certification";
  source_id: string;
}

export interface PacketSkillContent {
  name: string;
  evidence: PacketEvidenceRef[];
}

export type PacketSourceStatus = "current" | "edited" | "deleted";

interface PacketItemBase {
  source_id: string;
  included: boolean;
  highlight_rank: number | null;
  note: string | null;
  source_status: PacketSourceStatus;
}

export type PacketItem =
  | (PacketItemBase & { source_type: "win"; win: PacketWinContent })
  | (PacketItemBase & { source_type: "certification"; certification: PacketCertificationContent })
  | (PacketItemBase & { source_type: "skill"; skill: PacketSkillContent });

export interface PacketDetail extends PacketSummary {
  intro: string;
  goals: string;
  tag_section_ids: string[];
  document: PacketDocument;
  items: PacketItem[];
  drift: PacketDrift;
}

export interface PacketWriteItem {
  source_type: PacketSourceType;
  source_id: string;
  included: boolean;
  highlight_rank: number | null;
  note: string | null;
}

export interface PacketWrite {
  title: string;
  period_preset: PeriodPreset;
  period_start: string;
  period_end: string;
  template: PacketTemplate;
  tag_section_ids: string[];
  intro: string;
  goals: string;
  refresh_content: boolean;
  /** Null includes every win in the period. */
  role_job_id: string | null;
  items: PacketWriteItem[];
}

export interface PacketSourceWin {
  id: string;
  title: string;
  description: string | null;
  occurred_on: string;
  category: string;
  tags: Tag[];
}

export interface PacketSourceCertification extends PacketCertificationContent {
  id: string;
}

export interface PacketSourceSkill {
  id: string;
  name: string;
  evidence: PacketEvidenceRef[];
}

export interface PacketSource {
  wins: PacketSourceWin[];
  certifications: PacketSourceCertification[];
  skills: PacketSourceSkill[];
  counts: { wins: number; certifications: number; skills: number };
  latest_win_before: string | null;
  /** Wins in the period with no role, whatever role the source was filtered by. */
  unlinked_win_count: number;
}

export interface RoleBackfillPreview {
  /** Unlinked wins covered by exactly one role. */
  linkable: number;
  /** Unlinked wins covered by two or more roles, which are left alone. */
  ambiguous: number;
}

export interface RoleBackfillResult {
  linked: number;
  ambiguous: number;
}

export type ShareLinkStatus = "active" | "expired" | "revoked";

export type ShareLinkExpiryDays = 7 | 30 | 90;

export interface ShareLink {
  id: string;
  label: string;
  created_at: string;
  expires_at: string;
  revoked_at: string | null;
  first_opened_at: string | null;
  last_opened_at: string | null;
  open_count: number;
  status: ShareLinkStatus;
}

export interface CreatedShareLink {
  link: ShareLink;
  url: string;
}

export interface SharedPacket {
  document: PacketDocument;
  expires_at: string;
}
