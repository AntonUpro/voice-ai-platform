import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import PublicLayout from './components/PublicLayout.vue'
import HomePage from './pages/HomePage.vue'
import AuthPage from './pages/AuthPage.vue'
import './style.css'
import { organizations } from './pages/demo'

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
    { path: '/app', redirect: '/app/organizations/' + organizations[0].id },
    {
      path: '/app/organizations/:organizationId',
      name: 'cabinet',
      component: () => import('./pages/SessionPage.vue'),
    },
  ],
})

createApp(App).use(router).mount('#app')
