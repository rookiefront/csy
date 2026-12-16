import axios from 'axios'

const http = axios.create({
  // 页面和接口由 csy 的 toolbox 模块一起挂在宿主给的前缀下：
  //   页面 {prefix}/         接口 {prefix}/api/...
  // 所以接口地址一律写成相对路径（api/android/list），页面挂在哪个前缀、
  // 访问时带不带查询参数都不影响。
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