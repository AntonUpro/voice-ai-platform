import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import PublicLayout from './components/PublicLayout.vue'
import HomePage from './pages/HomePage.vue'
import AuthPage from './pages/AuthPage.vue'
import './style.css'
import { invitationLink } from './api/identity'

const cabinet = () => import('./pages/SessionPage.vue')

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      component: PublicLayout,
      children: [
        { path: '', component: HomePage },
        { path: 'login', component: AuthPage, props: { mode: 'login' } },
        { path: 'register', component: AuthPage, props: { mode: 'register' } },
        {
          path: 'verify-email',
          component: AuthPage,
          props: { mode: 'verify' },
        },
        {
          path: 'resend-verification',
          component: AuthPage,
          props: { mode: 'resend' },
        },
        {
          path: 'forgot-password',
          component: AuthPage,
          props: { mode: 'forgot' },
        },
        {
          path: 'reset-password',
          component: AuthPage,
          props: { mode: 'reset' },
        },
      ],
    },
    {
      path: '/invitations/accept',
      redirect: ({ hash }) => {
        const params = new URLSearchParams(hash.slice(1))
        invitationLink.id = params.get('organization_id') ?? ''
        invitationLink.token = params.get('token') ?? ''
        return { path: '/app/organizations', hash: '' }
      },
    },
    { path: '/app', component: cabinet },
    { path: '/app/profile', name: 'profile', component: cabinet },
    { path: '/app/organizations', name: 'organizations', component: cabinet },
    {
      path: '/app/organizations/:organizationId',
      redirect: (to) => to.path + '/settings',
    },
    {
      path: '/app/organizations/:organizationId/settings',
      name: 'cabinet',
      component: cabinet,
    },
    {
      path: '/app/organizations/:organizationId/onboarding',
      name: 'onboarding',
      component: cabinet,
    },
    {
      path: '/app/organizations/:organizationId/scenarios/:scenarioId(templates|archive|[a-f0-9-]{36})?',
      name: 'scenarios',
      component: cabinet,
    },
    {
      path: '/app/organizations/:organizationId/agents/:agentId(new|archive|[a-f0-9-]{36})?',
      name: 'agents',
      component: cabinet,
    },
    {
      path: '/app/organizations/:organizationId/audit',
      name: 'audit',
      component: cabinet,
    },
    {
      path: '/app/organizations/:organizationId/members',
      name: 'members',
      component: cabinet,
    },
    {
      path: '/app/organizations/:organizationId/ownership-transfers/:transferId',
      name: 'transfer',
      component: cabinet,
    },
  ],
})

createApp(App).use(router).mount('#app')
