import axios from 'axios'

const http = axios.create({
  // 由宿主（面板）同源提供 /api/toolbox/*，这里只写路径
  baseURL: '',
  timeout: 120000,
})

http.interceptors.response.use(
  (response) => response.data,
  (error) => Promise.reject(error),
)

export default function request(option) {
  return http(option)
}