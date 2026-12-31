import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import PublicLayout from './components/PublicLayout.vue'
import HomePage from './pages/HomePage.vue'
import './style.css'
import { organizations } from './pages/demo'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: PublicLayout, children: [{ path: '', component: HomePage }] },
    { path: '/app', redirect: '/app/organizations/' + organizations[0].id },
    {
      path: '/app/organizations/:organizationId',
      name: 'cabinet',
      component: () => import('./pages/CabinetDemo.vue'),
    },
  ],
})

createApp(App).use(router).mount('#app')
